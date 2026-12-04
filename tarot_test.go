package main

import (
	"bytes"
	"image/jpeg"
	"testing"
)

func TestCardToFilename(t *testing.T) {
	tests := map[string]string{
		"fool":              "major_arcana_fool.jpg",
		"King of Pentacles": "minor_arcana_pentacles_king.jpg",
		"ace_of_cups":       "minor_arcana_cups_ace.jpg",
		"major_arcana_sun":  "major_arcana_sun.jpg",
	}
	for in, want := range tests {
		if got := cardToFilename(in); got != want {
			t.Errorf("cardToFilename(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDeckIsComplete(t *testing.T) {
	if len(deck) != 78 {
		t.Fatalf("deck has %d cards, want 78", len(deck))
	}
	for _, name := range deck {
		if _, err := cardFS.ReadFile("cards/" + cardToFilename(name)); err != nil {
			t.Errorf("card %q has no image: %v", name, err)
		}
	}
}

func TestDrawRandomCards(t *testing.T) {
	cards, err := drawRandomCards(spreadSize, false)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, c := range cards {
		if seen[c.Name] || !deckSet[c.Name] || c.Reversed {
			t.Errorf("bad card %+v in %+v", c, cards)
		}
		seen[c.Name] = true
	}
	if _, err := drawRandomCards(len(deck)+1, false); err == nil {
		t.Error("expected error drawing more cards than the deck holds")
	}
}

func TestEncodeParseRoundTrip(t *testing.T) {
	in := []Card{{Name: "fool"}, {Name: "ace_of_cups", Reversed: true}, {Name: "tower"}}
	enc := encodeCards(in)
	if enc != "fool,ace_of_cups:r,tower" {
		t.Fatalf("encodeCards = %q", enc)
	}
	out, err := parseCards(enc)
	if err != nil {
		t.Fatal(err)
	}
	for i := range in {
		if in[i] != out[i] {
			t.Errorf("card %d: got %+v want %+v", i, out[i], in[i])
		}
	}
}

func TestParseCardsRejects(t *testing.T) {
	for _, s := range []string{"", "fool,tower", "fool,tower,sun,moon",
		"fool,fool,tower", "fool,tower,../etc/passwd", "fool,tower,sun:x"} {
		if _, err := parseCards(s); err == nil {
			t.Errorf("parseCards(%q) succeeded, want error", s)
		}
	}
}

func TestFormatCardName(t *testing.T) {
	if got := formatCardName(Card{Name: "king_of_pentacles", Reversed: true}); got != "King Of Pentacles (Reversed)" {
		t.Errorf("got %q", got)
	}
}

func TestRenderSpread(t *testing.T) {
	data, err := renderSpread([]Card{{Name: "fool"}, {Name: "sun", Reversed: true}, {Name: "ace_of_cups"}})
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if w := img.Bounds().Dx(); w != 3*500+2*20 {
		t.Errorf("spread width %d", w)
	}
}
