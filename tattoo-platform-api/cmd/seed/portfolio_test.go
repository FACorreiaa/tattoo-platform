package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/media"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/storage"
	"tt-platform-api/internal/platform/testdb"
)

// demoOwnerIn is the seeded demo studio's owner, as a principal.
func demoOwnerIn(t *testing.T, d testdb.DB) tenancy.Principal {
	t.Helper()
	p := tenancy.Principal{Role: string(rls.RoleOwner)}
	if err := d.Owner.QueryRow(context.Background(), `SELECT u.id, t.id FROM users u, tenants t
		WHERE u.email = 'demo@estudio.test' AND t.slug = 'demo'`).Scan(&p.UserID, &p.TenantID); err != nil {
		t.Fatal(err)
	}
	return p
}

// inDemo is a transaction in the demo studio as the system role: media, posts and
// post_media have FORCE RLS, so even the owner role needs both settings.
func inDemo(t *testing.T, d testdb.DB) pgx.Tx {
	t.Helper()
	ctx := context.Background()
	tx, err := d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', (SELECT id::text FROM tenants WHERE slug = 'demo'), true),
		set_config('app.role', 'system', true)`); err != nil {
		t.Fatal(err)
	}
	return tx
}

// publishedTitles are the demo studio's published posts' titles, sorted, and how many of
// their images are ready.
func publishedTitles(t *testing.T, d testdb.DB) (titles []string, ready int) {
	t.Helper()
	ctx := context.Background()
	tx := inDemo(t, d)
	rows, err := tx.Query(ctx, `SELECT p.title, count(*) FILTER (WHERE m.state = 'ready')
		FROM posts p JOIN post_media pm ON pm.post_id = p.id JOIN media m ON m.id = pm.media_id
		WHERE p.state = 'published' GROUP BY p.id, p.title ORDER BY p.title`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var title string
		var n int
		if err := rows.Scan(&title, &n); err != nil {
			t.Fatal(err)
		}
		titles = append(titles, title)
		ready += n
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return titles, ready
}

func encodeJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 64, 48))
	for i := range img.Pix {
		img.Pix[i] = 0x80
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func encodePNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 40, 40))
	for x := range 40 {
		for y := range 40 {
			img.Set(x, y, color.NRGBA{R: 200, G: 90, B: 40, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func diskStore(t *testing.T) storage.Store {
	t.Helper()
	st, _, err := storage.New(storage.Settings{Dir: t.TempDir()}, "dev", "http://localhost:5173")
	if err != nil {
		t.Fatal(err)
	}
	return st
}

// The demo studio's public page has something to show besides the work: a bio that says it
// is the demo studio, and two links.
func TestSeedGivesTheDemoStudioAProfile(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	if err := Run(ctx, d.Owner); err != nil {
		t.Fatal(err)
	}
	profile, err := tenancy.NewService(rls.New(d.Owner)).Profile(ctx, demoOwnerIn(t, d))
	if err != nil {
		t.Fatal(err)
	}
	if profile.Bio != demoBio {
		t.Errorf("bio = %q, want %q", profile.Bio, demoBio)
	}
	if len(profile.Links) != 2 {
		t.Errorf("links = %v, want two", profile.Links)
	}
}

// A reseed in the middle of the e2e suite keeps a cover the owner uploaded: the seed
// writes the bio and links, never the images.
func TestSeedKeepsTheDemoStudiosCover(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	if err := Run(ctx, d.Owner); err != nil {
		t.Fatal(err)
	}
	store := diskStore(t)
	owner := demoOwnerIn(t, d)
	svc, err := newPortfolio(d.Owner, store)
	if err != nil {
		t.Fatal(err)
	}
	cover, err := uploadReady(ctx, svc, store, owner, "cover", "image/jpeg", encodeJPEG(t))
	if err != nil {
		t.Fatal(err)
	}
	studios := tenancy.NewService(rls.New(d.Owner))
	if _, err := studios.UpdateProfile(ctx, owner, tenancy.ProfileInput{Bio: "x", Cover: &cover}); err != nil {
		t.Fatal(err)
	}

	if err := Run(ctx, d.Owner); err != nil {
		t.Fatal(err)
	}

	profile, err := studios.Profile(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	if profile.Cover == nil || profile.Cover.MediaID != cover {
		t.Errorf("cover after reseed = %+v, want %s", profile.Cover, cover)
	}
	if profile.Bio != demoBio {
		t.Errorf("bio after reseed = %q, want %q", profile.Bio, demoBio)
	}
}

// -media-dir publishes one post per JPEG, PNG or WebP file, through the upload, variants
// and post code the API uses, and a second run publishes nothing new. Files that are not
// such images are skipped; the type comes from the bytes, not the extension.
func TestSeedPublishesMediaDirOnce(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	if err := Run(ctx, d.Owner); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, data := range map[string][]byte{
		"Rosa no pulso.jpg":  encodeJPEG(t),
		"Andorinha.png":      encodePNG(t),
		"Serpente.webp":      encodePNG(t), // a PNG behind a WebP name: still published, as a PNG
		".DS_Store":          {0, 0, 0, 1, 'B', 'u', 'd', '1'},
		"notas.txt":          []byte("not an image"),
		"Rascunho falso.gif": []byte("GIF89a"),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "sub.jpg"), 0o750); err != nil {
		t.Fatal(err)
	}
	store := diskStore(t)

	n, err := PublishMediaDir(ctx, d.Owner, store, dir)
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Errorf("first run published %d, want 3", n)
	}
	n, err = PublishMediaDir(ctx, d.Owner, store, dir)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("second run published %d, want 0", n)
	}

	titles, ready := publishedTitles(t, d)
	want := []string{"Andorinha", "Rosa no pulso", "Serpente"}
	if !slices.Equal(titles, want) {
		t.Errorf("published titles = %v, want %v", titles, want)
	}
	if ready != 3 {
		t.Errorf("%d ready images, want 3", ready)
	}
	// Each post is tagged with one or two of the studio's styles, and the second run
	// (above) tagged nothing more. Only a post with no tag at all is tagged again.
	tagCounts := func() []int {
		t.Helper()
		tx := inDemo(t, d)
		rows, err := tx.Query(ctx, `SELECT count(ps.style_id) FROM posts p
			LEFT JOIN post_styles ps ON ps.post_id = p.id GROUP BY p.id, p.title ORDER BY p.title`)
		if err != nil {
			t.Fatal(err)
		}
		counts, err := pgx.CollectRows(rows, pgx.RowTo[int])
		if err != nil {
			t.Fatal(err)
		}
		_ = tx.Rollback(ctx)
		return counts
	}
	tagged := tagCounts()
	if len(tagged) != 3 || slices.Min(tagged) < 1 || slices.Max(tagged) > 2 || !slices.Contains(tagged, 2) {
		t.Errorf("tags per post = %v, want 1 or 2 on each of the 3, and a 2 among them", tagged)
	}
	clear := inDemo(t, d)
	if _, err := clear.Exec(ctx, `DELETE FROM post_styles WHERE post_id = (SELECT id FROM posts WHERE title = 'Andorinha')`); err != nil {
		t.Fatal(err)
	}
	if err := clear.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if n, err := PublishMediaDir(ctx, d.Owner, store, dir); err != nil || n != 0 {
		t.Fatalf("third run published %d, err %v", n, err)
	}
	if again := tagCounts(); !slices.Equal(again, tagged) {
		t.Errorf("tags per post after a third run = %v, want %v again", again, tagged)
	}
	// Each image's variants are in the store, where the public media path reads them.
	tx := inDemo(t, d)
	var withVariants int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM media WHERE state = 'ready' AND kind = 'post' AND cardinality(widths) > 0`).Scan(&withVariants); err != nil {
		t.Fatal(err)
	}
	if withVariants != 3 {
		t.Errorf("%d ready post media with variants, want 3", withVariants)
	}
	var id uuid.UUID
	var width int32
	var ext string
	if err := tx.QueryRow(ctx, `SELECT id, widths[1], variant_format FROM media WHERE kind = 'post' LIMIT 1`).Scan(&id, &width, &ext); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Stat(ctx, media.VariantKey(demoOwnerIn(t, d).TenantID, id, int(width), ext)); err != nil {
		t.Errorf("variant of %s not stored: %v", id, err)
	}
}

// A missing folder is a mistake in the command line, not an empty demo.
func TestSeedMediaDirMustExist(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	if err := Run(ctx, d.Owner); err != nil {
		t.Fatal(err)
	}
	if _, err := PublishMediaDir(ctx, d.Owner, diskStore(t), filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("PublishMediaDir on a missing folder succeeded")
	}
}
