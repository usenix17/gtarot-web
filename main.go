package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/time/rate"
)

//go:embed static
var staticFS embed.FS

// config holds runtime settings; each flag falls back to an env var.
type config struct {
	port       string
	model      string
	reversals  bool
	trustProxy bool
}

// drawResponse is the JSON returned by POST /api/draw. Spread is the encoded
// card list the client passes back to /api/spread and /api/interpret.
type drawResponse struct {
	Spread string `json:"spread"`
	Cards  []Card `json:"cards"`
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envBool(key string) bool {
	v, _ := strconv.ParseBool(os.Getenv(key))
	return v
}

func main() {
	var cfg config
	flag.StringVar(&cfg.port, "port", envOr("PORT", "8080"), "HTTP server port (env: PORT)")
	// Model is config, not code, so a Google model retirement needs no rebuild.
	flag.StringVar(&cfg.model, "model", envOr("GEMINI_MODEL", "gemini-2.5-flash"),
		"Gemini model name (env: GEMINI_MODEL)")
	flag.BoolVar(&cfg.reversals, "reversals", envBool("REVERSALS"),
		"allow reversed cards (env: REVERSALS)")
	flag.BoolVar(&cfg.trustProxy, "trust-proxy", envBool("TRUST_PROXY"),
		"use X-Forwarded-For for client IPs (env: TRUST_PROXY)")
	flag.Parse()

	apiKey := os.Getenv("GEMINI_API_KEY")
	if apiKey == "" {
		log.Fatal("GEMINI_API_KEY environment variable is required")
	}

	srv := &http.Server{
		Addr:              ":" + cfg.port,
		Handler:           newHandler(cfg, newGemini(cfg.model, apiKey)),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		// Long enough for a full streamed reading, but still bounded.
		WriteTimeout: geminiTimeout + 30*time.Second,
		IdleTimeout:  2 * time.Minute,
	}

	log.Printf("Starting tarot web server on :%s", cfg.port)
	log.Printf("Using Gemini model: %s (reversals=%t, trust-proxy=%t)",
		cfg.model, cfg.reversals, cfg.trustProxy)
	log.Fatal(srv.ListenAndServe())
}

// newHandler wires routes and per-IP rate limits.
func newHandler(cfg config, gem *gemini) http.Handler {
	// Readings cost Gemini quota, so they get a much tighter budget.
	readLimit := newIPLimiter(rate.Every(10*time.Second), 3)
	drawLimit := newIPLimiter(rate.Every(2*time.Second), 20)
	readLimit.pruneEvery(time.Minute)
	drawLimit.pruneEvery(time.Minute)

	static, err := fs.Sub(staticFS, "static")
	if err != nil {
		panic(err)
	}

	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(static))
	mux.HandleFunc("POST /api/draw", drawLimit.middleware(cfg.trustProxy, handleDraw(cfg.reversals)))
	mux.HandleFunc("GET /api/spread", drawLimit.middleware(cfg.trustProxy, handleSpread))
	mux.HandleFunc("GET /api/interpret", readLimit.middleware(cfg.trustProxy, handleInterpret(gem)))
	return mux
}

func handleDraw(reversals bool) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		cards, err := drawRandomCards(spreadSize, reversals)
		if err != nil {
			log.Printf("draw: %v", err)
			http.Error(w, "could not draw cards", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(drawResponse{Spread: encodeCards(cards), Cards: cards}); err != nil {
			log.Printf("draw: encode response: %v", err)
		}
	}
}

func handleSpread(w http.ResponseWriter, r *http.Request) {
	cards, err := parseCards(r.URL.Query().Get("cards"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	img, err := renderSpread(cards)
	if err != nil {
		log.Printf("spread: %v", err)
		http.Error(w, "could not render spread", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	// The image depends only on the query, so it can be cached forever.
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	if _, err := w.Write(img); err != nil {
		log.Printf("spread: write: %v", err)
	}
}

func buildPrompt(cards []Card) string {
	cardList := make([]string, len(cards))
	for i, card := range cards {
		cardList[i] = fmt.Sprintf("%d. %s", i+1, formatCardName(card))
	}
	return promptText + "\n\nThe querent has drawn the following three cards in this order:\n" +
		strings.Join(cardList, "\n") + "\n\nPlease provide your interpretation."
}

func handleInterpret(gem *gemini) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cards, err := parseCards(r.URL.Query().Get("cards"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming not supported", http.StatusInternalServerError)
			return
		}

		body, err := gem.open(r.Context(), buildPrompt(cards))
		if err != nil {
			// Details stay in the server log; the client gets a generic message.
			log.Printf("interpret: %v", err)
			http.Error(w, "the oracle is unavailable right now, please try again later",
				http.StatusBadGateway)
			return
		}
		defer body.Close()

		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")

		err = readStream(body, func(text string) error {
			data, err := json.Marshal(text)
			if err != nil {
				return err
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
				return err
			}
			flusher.Flush()
			return nil
		})
		if err != nil {
			if r.Context().Err() != nil {
				return // client went away; nothing left to tell it
			}
			log.Printf("interpret: stream: %v", err)
			msg, _ := json.Marshal("the reading was interrupted, please try again")
			fmt.Fprintf(w, "event: error\ndata: %s\n\n", msg)
			flusher.Flush()
			return
		}

		fmt.Fprint(w, "data: [DONE]\n\n")
		flusher.Flush()
	}
}
