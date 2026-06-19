package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
)

// spread store keeps generated spreads in memory keyed by ID
var (
	spreads   = make(map[string]*reading)
	spreadsMu sync.RWMutex
	idCounter int
	idMu      sync.Mutex
)

type reading struct {
	Cards     []Card
	SpreadPNG []byte
}

func nextID() string {
	idMu.Lock()
	defer idMu.Unlock()
	idCounter++
	return fmt.Sprintf("%d", idCounter)
}

// drawResponse is the JSON returned by POST /api/draw
type drawResponse struct {
	ID    string `json:"id"`
	Cards []Card `json:"cards"`
}

func main() {
	port := flag.String("port", "8080", "HTTP server port")
	// Default model is overridable via GEMINI_MODEL env (or -model flag), so a
	// future model retirement is a config change, not a rebuild. gemma-3-4b-it
	// was retired by Google (404); gemini-2.5-flash is the current default.
	defaultModel := os.Getenv("GEMINI_MODEL")
	if defaultModel == "" {
		defaultModel = "gemini-2.5-flash"
	}
	model := flag.String("model", defaultModel, "Gemini model name (env: GEMINI_MODEL)")
	flag.Parse()

	apiKey := os.Getenv("GEMINI_API_KEY")
	if apiKey == "" {
		log.Fatal("GEMINI_API_KEY environment variable is required")
	}

	http.Handle("/", http.FileServer(http.Dir("static")))

	http.HandleFunc("/api/draw", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		cards, err := drawRandomCards(3, false)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		spreadPNG, err := renderSpread(cards)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		id := nextID()
		spreadsMu.Lock()
		spreads[id] = &reading{Cards: cards, SpreadPNG: spreadPNG}
		spreadsMu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(drawResponse{ID: id, Cards: cards})
	})

	http.HandleFunc("/api/spread", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		spreadsMu.RLock()
		rd, ok := spreads[id]
		spreadsMu.RUnlock()
		if !ok {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}

		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(rd.SpreadPNG)
	})

	http.HandleFunc("/api/interpret", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		spreadsMu.RLock()
		rd, ok := spreads[id]
		spreadsMu.RUnlock()
		if !ok {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}

		// Build the prompt with card info
		var cardList []string
		for i, card := range rd.Cards {
			cardList = append(cardList, fmt.Sprintf("%d. %s", i+1, formatCardName(card)))
		}
		userPrompt := promptText + "\n\nThe querent has drawn the following three cards in this order:\n" + strings.Join(cardList, "\n") + "\n\nPlease provide your interpretation."

		// Call Gemini streaming API
		geminiURL := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:streamGenerateContent?alt=sse&key=%s", *model, apiKey)

		geminiReq := map[string]interface{}{
			"contents": []map[string]interface{}{
				{
					"parts": []map[string]string{
						{"text": userPrompt},
					},
				},
			},
		}
		reqBody, _ := json.Marshal(geminiReq)

		resp, err := http.Post(geminiURL, "application/json", strings.NewReader(string(reqBody)))
		if err != nil {
			http.Error(w, "gemini error: "+err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			var errBody map[string]interface{}
			json.NewDecoder(resp.Body).Decode(&errBody)
			errMsg, _ := json.Marshal(errBody)
			http.Error(w, "gemini API error: "+string(errMsg), http.StatusBadGateway)
			return
		}

		// Set up SSE
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")

		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming not supported", http.StatusInternalServerError)
			return
		}

		// Gemini SSE stream: each line is "data: {json}\n\n"
		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			line := scanner.Text()
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			jsonData := strings.TrimPrefix(line, "data: ")

			var geminiResp struct {
				Candidates []struct {
					Content struct {
						Parts []struct {
							Text string `json:"text"`
						} `json:"parts"`
					} `json:"content"`
					FinishReason string `json:"finishReason"`
				} `json:"candidates"`
			}
			if err := json.Unmarshal([]byte(jsonData), &geminiResp); err != nil {
				continue
			}

			for _, candidate := range geminiResp.Candidates {
				for _, part := range candidate.Content.Parts {
					if part.Text != "" {
						data, _ := json.Marshal(part.Text)
						fmt.Fprintf(w, "data: %s\n\n", data)
						flusher.Flush()
					}
				}
			}
		}

		fmt.Fprintf(w, "data: [DONE]\n\n")
		flusher.Flush()
	})

	log.Printf("Starting tarot web server on :%s", *port)
	log.Printf("Using Gemini model: %s", *model)
	log.Fatal(http.ListenAndServe(":"+*port, nil))
}
