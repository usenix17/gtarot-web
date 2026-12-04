package main

import (
	"net/http/httptest"
	"testing"
	"time"

	"golang.org/x/time/rate"
)

func TestIPLimiter(t *testing.T) {
	l := newIPLimiter(rate.Every(time.Minute), 2)
	now := time.Now()
	if !l.allow("a", now) || !l.allow("a", now) {
		t.Fatal("burst should be allowed")
	}
	if l.allow("a", now) {
		t.Error("third request should be limited")
	}
	if !l.allow("b", now) {
		t.Error("other IPs must have their own bucket")
	}
	l.prune(now.Add(visitorTTL + time.Second))
	if len(l.visitors) != 0 {
		t.Errorf("prune left %d visitors", len(l.visitors))
	}
}

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.9:1234"
	r.Header.Set("X-Forwarded-For", "1.1.1.1, 203.0.113.7")
	if got := clientIP(r, false); got != "10.0.0.9" {
		t.Errorf("untrusted: got %q", got)
	}
	if got := clientIP(r, true); got != "203.0.113.7" {
		t.Errorf("trusted: got %q", got)
	}
}
