package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

const testKey = "SECRET-TEST-KEY"

// fakeGemini serves a canned SSE body and records the request it saw.
func fakeGemini(t *testing.T, status int, body string, gotKey *string) *gemini {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*gotKey = r.Header.Get("x-goog-api-key")
		if r.URL.Query().Has("key") {
			t.Error("API key must not be sent in the URL")
		}
		w.WriteHeader(status)
		io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	g := newGemini("test-model", testKey)
	g.baseURL = srv.URL
	return g
}

func get(t *testing.T, h http.Handler, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func TestDrawThenSpread(t *testing.T) {
	var key string
	h := newHandler(config{}, fakeGemini(t, 200, "", &key))

	rec := get(t, h, "POST", "/api/draw")
	if rec.Code != 200 {
		t.Fatalf("draw: %d %s", rec.Code, rec.Body)
	}
	var resp drawResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	rec = get(t, h, "GET", "/api/spread?cards="+url.QueryEscape(resp.Spread))
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("spread: %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	if rec = get(t, h, "GET", "/api/spread?cards=bogus"); rec.Code != 400 {
		t.Errorf("bad spread: got %d", rec.Code)
	}
}

func TestInterpretStreams(t *testing.T) {
	var key string
	sse := "data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"Hello\"}]}}]}\n\n" +
		"data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\" seeker\"}]}}]}\n\n"
	h := newHandler(config{}, fakeGemini(t, 200, sse, &key))

	rec := get(t, h, "GET", "/api/interpret?cards=fool,tower,sun")
	body := rec.Body.String()
	if rec.Code != 200 || !strings.Contains(body, `data: "Hello"`) ||
		!strings.Contains(body, `data: " seeker"`) || !strings.HasSuffix(body, "data: [DONE]\n\n") {
		t.Fatalf("unexpected stream %d:\n%s", rec.Code, body)
	}
	if key != testKey {
		t.Errorf("upstream got key %q", key)
	}
}

func TestInterpretUpstreamErrorHidesDetails(t *testing.T) {
	var key string
	h := newHandler(config{}, fakeGemini(t, 403, `{"error":{"message":"internal detail"}}`, &key))
	rec := get(t, h, "GET", "/api/interpret?cards=fool,tower,sun")
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("got %d", rec.Code)
	}
	if b := rec.Body.String(); strings.Contains(b, "internal detail") || strings.Contains(b, testKey) {
		t.Errorf("leaked upstream details: %s", b)
	}
}

func TestInterpretUnreachableHidesKey(t *testing.T) {
	g := newGemini("m", testKey)
	g.baseURL = "http://127.0.0.1:1"
	rec := get(t, newHandler(config{}, g), "GET", "/api/interpret?cards=fool,tower,sun")
	if rec.Code != http.StatusBadGateway || strings.Contains(rec.Body.String(), testKey) {
		t.Errorf("got %d %s", rec.Code, rec.Body)
	}
}

func TestInterpretMidStreamError(t *testing.T) {
	var key string
	sse := "data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"Hi\"}]}}]}\n\n" +
		"data: {\"error\":{\"message\":\"overloaded\"}}\n\n"
	rec := get(t, newHandler(config{}, fakeGemini(t, 200, sse, &key)), "GET", "/api/interpret?cards=fool,tower,sun")
	body := rec.Body.String()
	if !strings.Contains(body, "event: error") || strings.Contains(body, "[DONE]") || strings.Contains(body, "overloaded") {
		t.Errorf("unexpected stream:\n%s", body)
	}
}

func TestInterpretRateLimited(t *testing.T) {
	var key string
	h := newHandler(config{}, fakeGemini(t, 200, "", &key))
	codes := []int{}
	for range 5 {
		codes = append(codes, get(t, h, "GET", "/api/interpret?cards=fool,tower,sun").Code)
	}
	if codes[len(codes)-1] != http.StatusTooManyRequests {
		t.Errorf("expected 429 after burst, got %v", codes)
	}
}

func TestStaticIndex(t *testing.T) {
	var key string
	rec := get(t, newHandler(config{}, fakeGemini(t, 200, "", &key)), "GET", "/")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "<html") {
		t.Errorf("index: %d", rec.Code)
	}
}
