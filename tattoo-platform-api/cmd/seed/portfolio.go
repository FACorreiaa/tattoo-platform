package main

// The demo studio's public profile, and -media-dir: one published post per image in a
// folder, made through the same upload, variants and post code the API runs (ruling 11:
// the seed ships no photos of its own).

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/portfolio"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/jobs"
	"tt-platform-api/internal/platform/media"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/storage"
)

// demoBio says what the studio is: sample data is never shown without saying it is the
// demo studio (DESIGN.md, section 12).
const demoBio = "Este é o estúdio de demonstração: os clientes e as publicações são de exemplo.\n" + //nolint:misspell // pt-PT
	"Linha fina e blackwork, só por marcação."

// demoLinks are the demo studio's two links, in fictional ranges like its clients.
var demoLinks = []tenancy.Link{
	{Kind: "instagram", Value: "tp.demo.estudio"},
	{Kind: "email", Value: "marcacoes@estudio.test"},
}

// demoOwner is the demo studio's owner, as a principal: the seed acts as them, as the
// console would.
func demoOwner(ctx context.Context, runner *rls.Runner) (tenancy.Principal, error) {
	p := tenancy.Principal{Role: string(rls.RoleOwner)}
	err := runner.Global(ctx, func(q *sqlc.Queries) error {
		t, err := q.GetTenantBySlug(ctx, studios[0].slug)
		if err != nil {
			return err
		}
		p.TenantID = t.ID
		p.UserID, err = q.EnsureUserByEmail(ctx, studios[0].ownerEmail)
		return err
	})
	if err != nil {
		return tenancy.Principal{}, fmt.Errorf("demo owner: %w", err)
	}
	return p, nil
}

// seedDemoProfile writes the demo studio's bio and links through the service the API
// uses, and keeps its logo and cover: a reseed in the middle of the e2e suite must not
// take away an image an earlier spec uploaded.
func seedDemoProfile(ctx context.Context, runner *rls.Runner) error {
	owner, err := demoOwner(ctx, runner)
	if err != nil {
		return err
	}
	studios := tenancy.NewService(runner)
	current, err := studios.Profile(ctx, owner)
	if err != nil {
		return fmt.Errorf("demo profile: %w", err)
	}
	_, err = studios.UpdateProfile(ctx, owner, tenancy.ProfileInput{
		Bio: demoBio, Links: demoLinks, Logo: mediaIDOf(current.Logo), Cover: mediaIDOf(current.Cover),
	})
	if err != nil {
		return fmt.Errorf("demo profile: %w", err)
	}
	return nil
}

func mediaIDOf(img *tenancy.Image) *uuid.UUID {
	if img == nil {
		return nil
	}
	return &img.MediaID
}

// newPortfolio is the portfolio service on the owner pool, with a job inserter: Complete
// queues the variants job in its own transaction, as it does for the API.
func newPortfolio(ownerPool *pgxpool.Pool, store storage.Store) (*portfolio.Service, error) {
	ins, err := jobs.NewInserter(ownerPool)
	if err != nil {
		return nil, err
	}
	runner := rls.New(ownerPool).WithJobs(ins)
	return portfolio.NewService(runner, store, tenancy.NewService(runner), now), nil
}

// uploadReady uploads data as a media of kind, as the console does (create, store the
// original, complete), then makes its variants with the job's own code. The seed has no
// River worker: the job Complete queued stays for the server, which finds the media
// ready and does nothing.
func uploadReady(ctx context.Context, svc *portfolio.Service, store storage.Store, p tenancy.Principal, kind, contentType string, data []byte) (uuid.UUID, error) {
	size := int64(len(data))
	up, err := svc.CreateUpload(ctx, p, kind, contentType, size)
	if err != nil {
		return uuid.Nil, err
	}
	if err := store.Put(ctx, media.OriginalKey(p.TenantID, up.MediaID), bytes.NewReader(data), size, contentType); err != nil {
		return uuid.Nil, fmt.Errorf("store original: %w", err)
	}
	if _, err := svc.Complete(ctx, p, up.MediaID); err != nil {
		return uuid.Nil, err
	}
	if err := svc.MakeVariants(ctx, p.TenantID, up.MediaID); err != nil {
		return uuid.Nil, err
	}
	m, err := svc.Get(ctx, p, up.MediaID)
	if err != nil {
		return uuid.Nil, err
	}
	if m.State != "ready" {
		return uuid.Nil, fmt.Errorf("variants: media is %s (%s)", m.State, m.FailureReason)
	}
	return up.MediaID, nil
}

// PublishMediaDir publishes, as the demo studio's owner, one post for each JPEG, PNG or
// WebP file in dir (not its subfolders), titled with the file's name without its
// extension, and returns how many it published. The type comes from the bytes; hidden
// files, files over the upload limit and anything else are skipped, and said so in the log. The title is the key: a file whose title a post of
// the studio already has is skipped, so a second run publishes nothing. The title is
// public, so name the files as the posts should be called. Files go in name order, so the
// last name is the newest post.
func PublishMediaDir(ctx context.Context, ownerPool *pgxpool.Pool, store storage.Store, dir string) (int, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, fmt.Errorf("media dir: %w", err)
	}
	svc, err := newPortfolio(ownerPool, store)
	if err != nil {
		return 0, err
	}
	owner, err := demoOwner(ctx, rls.New(ownerPool))
	if err != nil {
		return 0, err
	}
	posts, err := svc.ListPosts(ctx, owner, "")
	if err != nil {
		return 0, err
	}
	titles := make(map[string]bool, len(posts))
	for i := range posts {
		titles[posts[i].Title] = true
	}
	published := 0
	for _, e := range entries {
		name := e.Name()
		title := strings.TrimSpace(strings.TrimSuffix(name, filepath.Ext(name)))
		if !e.Type().IsRegular() || strings.HasPrefix(name, ".") || title == "" || titles[title] {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return published, fmt.Errorf("media dir: %w", err)
		}
		if info.Size() < 1 || info.Size() > media.MaxBytes {
			slog.WarnContext(ctx, "media dir: skipped, an upload is 1 byte to 20 MiB", "file", name, "bytes", info.Size())
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return published, fmt.Errorf("media dir: %w", err)
		}
		contentType := http.DetectContentType(data)
		if !media.AllowedType(contentType) {
			slog.InfoContext(ctx, "media dir: skipped, not a JPEG, PNG or WebP image", "file", name)
			continue
		}
		id, err := uploadReady(ctx, svc, store, owner, portfolio.KindPost, contentType, data)
		if err != nil {
			return published, fmt.Errorf("media dir: %s: %w", name, err)
		}
		images := []portfolio.ImageInput{{MediaID: id}}
		if _, err := svc.CreatePost(ctx, owner, portfolio.PostInput{Title: &title, Images: &images, Publish: true}); err != nil {
			return published, fmt.Errorf("media dir: %s: %w", name, err)
		}
		titles[title] = true
		published++
	}
	return published, nil
}
