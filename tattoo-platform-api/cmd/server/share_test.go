package main

import (
	"testing"

	"tt-platform-api/internal/features/portfolio"
)

func TestSharedImageIsTheCoverAtSharingSize(t *testing.T) {
	src := func(url string, box int) portfolio.PublicSource {
		return portfolio.PublicSource{URL: url, Box: box, Width: box, Height: box * 5 / 4}
	}
	post := portfolio.PublicPost{Cover: 1, Images: []portfolio.PublicImage{
		{Sources: []portfolio.PublicSource{src("/first", 800)}},
		{Alt: "Lobo", Sources: []portfolio.PublicSource{src("/400", 400), src("/800", 800), src("/1600", 1600)}},
	}}
	if img, ok := sharedImage(&post); !ok || img.Path != "/800" || img.Width != 800 || img.Height != 1000 || img.Alt != "Lobo" {
		t.Errorf("image = %+v, %v", img, ok)
	}
	// A photo smaller than every size has one variant, labelled with its own width.
	post.Images[1].Sources = []portfolio.PublicSource{src("/950", 950)}
	if img, ok := sharedImage(&post); !ok || img.Path != "/950" {
		t.Errorf("one large variant = %+v, %v", img, ok)
	}
	post.Images[1].Sources = []portfolio.PublicSource{src("/400.png", 400), src("/800.png", 800)}
	if img, ok := sharedImage(&post); !ok || img.Path != "/400.png" {
		t.Errorf("a PNG = %+v, %v, want the 400 one", img, ok)
	}
	if _, ok := sharedImage(&portfolio.PublicPost{}); ok {
		t.Error("a post without photos has one to share")
	}
}
