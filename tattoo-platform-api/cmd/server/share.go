package main

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"

	"tt-platform-api/internal/features/portfolio"
	"tt-platform-api/internal/features/sharing"
)

// sharedPosts gives link previews the published posts, through the portfolio's own public
// reads: a draft is as unknown to them as to a visitor.
type sharedPosts struct{ portfolio *portfolio.Service }

func (p sharedPosts) LatestImage(ctx context.Context, slug string) (*sharing.Image, error) {
	page, err := p.portfolio.ListPublicPosts(ctx, slug, portfolio.PublicQuery{Limit: 1})
	if err != nil || len(page.Posts) == 0 {
		return nil, err
	}
	img, ok := sharedImage(&page.Posts[0])
	if !ok {
		return nil, nil //nolint:nilnil // no photo to show
	}
	return &img, nil
}

func (p sharedPosts) Post(ctx context.Context, slug string, id uuid.UUID) (sharing.Post, error) {
	post, err := p.portfolio.GetPublicPost(ctx, slug, id)
	if errors.Is(err, portfolio.ErrPostNotFound) || errors.Is(err, portfolio.ErrStudioNotFound) {
		return sharing.Post{}, sharing.ErrNotFound
	}
	if err != nil {
		return sharing.Post{}, err
	}
	img, ok := sharedImage(&post)
	if !ok {
		return sharing.Post{}, sharing.ErrNotFound
	}
	return sharing.Post{Title: post.Title, Caption: post.Caption, Image: img}, nil
}

// sharedImage is the post's cover, in the size to share.
func sharedImage(post *portfolio.PublicPost) (sharing.Image, bool) {
	if post.Cover >= len(post.Images) || len(post.Images[post.Cover].Sources) == 0 {
		return sharing.Image{}, false
	}
	img := &post.Images[post.Cover]
	src := img.Sources[sharing.Largest(len(img.Sources), strings.HasSuffix(img.Sources[0].URL, ".png"), func(i int) int { return img.Sources[i].Box })]
	return sharing.Image{Path: src.URL, Width: src.Width, Height: src.Height, Alt: img.Alt}, true
}
