package main

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"math/rand/v2"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/fogleman/gg"
)

//go:embed cards/*.jpg
var cardFS embed.FS

//go:embed prompt.txt
var promptText string

// spreadSize is the number of cards in a reading.
const spreadSize = 3

// reversedSuffix marks a reversed card in an encoded spread.
const reversedSuffix = ":r"

// deck holds every card name, loaded once from the embedded images.
var deck, deckSet = mustLoadDeck()

// Card stores the name of a card and whether it should be reversed
type Card struct {
	Name     string `json:"name"`
	Reversed bool   `json:"reversed"`
}

// cardToFilename maps card names to their embedded image filenames
func cardToFilename(card string) string {
	card = strings.ToLower(card)
	card = strings.ReplaceAll(card, " ", "_")
	card = strings.ReplaceAll(card, "-", "_")
	if strings.HasPrefix(card, "major_") || strings.HasPrefix(card, "minor_") {
		return card + ".jpg"
	}
	if strings.Contains(card, "_of_") {
		parts := strings.Split(card, "_of_")
		return fmt.Sprintf("minor_arcana_%s_%s.jpg", parts[1], parts[0])
	}
	return "major_arcana_" + card + ".jpg"
}

// loadCardImage reads a card image from the embedded filesystem
func loadCardImage(card string) (image.Image, error) {
	filename := "cards/" + cardToFilename(card)

	data, err := cardFS.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("could not read embedded card %s: %w", filename, err)
	}

	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("could not decode %s: %w", filename, err)
	}

	return img, nil
}

// renderSpread renders the given cards into a horizontal spread and returns JPEG bytes
func renderSpread(cards []Card) ([]byte, error) {
	if len(cards) == 0 {
		return nil, errors.New("no cards provided")
	}

	cardImages := make([]image.Image, 0, len(cards))
	for _, card := range cards {
		img, err := loadCardImage(card.Name)
		if err != nil {
			return nil, fmt.Errorf("failed to load card '%s': %w", card.Name, err)
		}
		if card.Reversed {
			w := img.Bounds().Dx()
			h := img.Bounds().Dy()
			reversed := gg.NewContext(w, h)
			reversed.RotateAbout(gg.Radians(180), float64(w)/2, float64(h)/2)
			reversed.DrawImage(img, 0, 0)
			img = reversed.Image()
		}
		cardImages = append(cardImages, img)
	}

	cardWidth := cardImages[0].Bounds().Dx()
	cardHeight := cardImages[0].Bounds().Dy()
	spacing := 20
	totalWidth := len(cardImages)*cardWidth + (len(cardImages)-1)*spacing

	dc := gg.NewContext(totalWidth, cardHeight)
	dc.SetRGB(1, 1, 1)
	dc.Clear()

	x := 0
	for _, img := range cardImages {
		dc.DrawImageAnchored(img, x+cardWidth/2, cardHeight/2, 0.5, 0.5)
		x += cardWidth + spacing
	}

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dc.Image(), &jpeg.Options{Quality: 88}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// getAllCardNames retrieves all card names from the embedded filesystem
func getAllCardNames() ([]string, error) {
	entries, err := cardFS.ReadDir("cards")
	if err != nil {
		return nil, err
	}

	var cardNames []string
	for _, entry := range entries {
		base := strings.TrimSuffix(entry.Name(), ".jpg")
		if strings.HasPrefix(base, "major_arcana_") {
			cardNames = append(cardNames, strings.TrimPrefix(base, "major_arcana_"))
		} else if strings.HasPrefix(base, "minor_arcana_") {
			parts := strings.Split(base, "_")
			if len(parts) >= 4 {
				cardNames = append(cardNames, fmt.Sprintf("%s_of_%s", strings.Join(parts[3:], "_"), parts[2]))
			}
		}
	}
	sort.Strings(cardNames)

	return cardNames, nil
}

// mustLoadDeck builds the card list and a lookup set; it panics on a broken embed.
func mustLoadDeck() ([]string, map[string]bool) {
	names, err := getAllCardNames()
	if err != nil {
		panic(err)
	}
	set := make(map[string]bool, len(names))
	for _, n := range names {
		set[n] = true
	}
	return names, set
}

// drawRandomCards selects a specified number of random cards
func drawRandomCards(num int, allowReverse bool) ([]Card, error) {
	if num > len(deck) {
		return nil, fmt.Errorf("requested %d cards, but only %d are available", num, len(deck))
	}

	cards := make([]Card, 0, num)
	for _, i := range rand.Perm(len(deck))[:num] {
		reversed := allowReverse && rand.IntN(2) == 0
		cards = append(cards, Card{Name: deck[i], Reversed: reversed})
	}
	return cards, nil
}

// encodeCards turns a spread into the compact form used in API query strings.
func encodeCards(cards []Card) string {
	parts := make([]string, len(cards))
	for i, c := range cards {
		parts[i] = c.Name
		if c.Reversed {
			parts[i] += reversedSuffix
		}
	}
	return strings.Join(parts, ",")
}

// parseCards decodes and validates an encoded spread from a client.
func parseCards(s string) ([]Card, error) {
	parts := strings.Split(s, ",")
	if len(parts) != spreadSize {
		return nil, fmt.Errorf("expected %d cards", spreadSize)
	}
	seen := make(map[string]bool, len(parts))
	cards := make([]Card, 0, len(parts))
	for _, p := range parts {
		name, reversed := strings.CutSuffix(p, reversedSuffix)
		if !deckSet[name] {
			return nil, fmt.Errorf("unknown card %q", name)
		}
		if seen[name] {
			return nil, fmt.Errorf("duplicate card %q", name)
		}
		seen[name] = true
		cards = append(cards, Card{Name: name, Reversed: reversed})
	}
	return cards, nil
}

// formatCardName returns a human-readable card name
func formatCardName(card Card) string {
	words := strings.Fields(strings.ReplaceAll(card.Name, "_", " "))
	for i, w := range words {
		r, size := utf8.DecodeRuneInString(w)
		words[i] = string(unicode.ToUpper(r)) + w[size:]
	}
	name := strings.Join(words, " ")
	if card.Reversed {
		name += " (Reversed)"
	}
	return name
}
