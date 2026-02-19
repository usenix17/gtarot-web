package main

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math/rand"
	"strings"
	"time"

	"github.com/fogleman/gg"
)

//go:embed cards/*.png
var cardFS embed.FS

//go:embed prompt.txt
var promptText string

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
		return card + ".png"
	}
	if strings.Contains(card, "_of_") {
		parts := strings.Split(card, "_of_")
		return fmt.Sprintf("minor_arcana_%s_%s.png", parts[1], parts[0])
	}
	return "major_arcana_" + card + ".png"
}

// loadCardImage reads a PNG image from the embedded filesystem
func loadCardImage(card string) (image.Image, error) {
	filename := "cards/" + cardToFilename(card)

	data, err := cardFS.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("could not read embedded card %s: %w", filename, err)
	}

	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("could not decode PNG %s: %w", filename, err)
	}

	return img, nil
}

// renderSpread renders the given cards into a horizontal spread and returns PNG bytes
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
	totalHeight := cardHeight

	dc := gg.NewContext(totalWidth, totalHeight)
	dc.SetRGB(1, 1, 1)
	dc.Clear()

	x := 0
	for _, img := range cardImages {
		dc.DrawImageAnchored(img, x+cardWidth/2, cardHeight/2, 0.5, 0.5)
		x += cardWidth + spacing
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, dc.Image()); err != nil {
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
		base := strings.TrimSuffix(entry.Name(), ".png")
		if strings.HasPrefix(base, "major_arcana_") {
			cardNames = append(cardNames, strings.TrimPrefix(base, "major_arcana_"))
		} else if strings.HasPrefix(base, "minor_arcana_") {
			parts := strings.Split(base, "_")
			if len(parts) >= 4 {
				cardNames = append(cardNames, fmt.Sprintf("%s_of_%s", strings.Join(parts[3:], "_"), parts[2]))
			}
		}
	}

	return cardNames, nil
}

// drawRandomCards selects a specified number of random cards
func drawRandomCards(num int, allowReverse bool) ([]Card, error) {
	allCards, err := getAllCardNames()
	if err != nil {
		return nil, err
	}

	if num > len(allCards) {
		return nil, fmt.Errorf("requested %d cards, but only %d are available", num, len(allCards))
	}

	rand.Seed(time.Now().UnixNano())
	rand.Shuffle(len(allCards), func(i, j int) {
		allCards[i], allCards[j] = allCards[j], allCards[i]
	})

	var cards []Card
	for i := 0; i < num; i++ {
		reversed := false
		if allowReverse {
			reversed = rand.Intn(2) == 0
		}
		cards = append(cards, Card{Name: allCards[i], Reversed: reversed})
	}

	return cards, nil
}

// formatCardName returns a human-readable card name
func formatCardName(card Card) string {
	name := strings.ReplaceAll(card.Name, "_", " ")
	name = strings.Title(name)
	if card.Reversed {
		name += " (Reversed)"
	}
	return name
}
