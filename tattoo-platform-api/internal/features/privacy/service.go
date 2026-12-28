// Package privacy answers a client's GDPR requests: everything the studio holds about them, as a
// file, and erasing it.
//
// It reads and deletes across the tables of every feature, because what is a person's does not
// stop at one. It runs its own queries (db/queries/privacy.sql) and goes to another feature only
// for what a query cannot do: files in the store, and events in an artist's own calendar.
package privacy

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/agenda"
	"tt-platform-api/internal/features/portfolio"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/storage"
)

var (
	// ErrNotFound means the studio has no client with that id.
	ErrNotFound = errors.New("privacy: client not found")
	// ErrOwnerOnly means the caller is not the studio's owner. The HTTP access guard refuses
	// them first; this is the same rule for any other caller, because the erase runs as the
	// system.
	ErrOwnerOnly = errors.New("privacy: owner only")

	// errChanged: something of the person's was stored, moved or deleted before the erase held
	// it all.
	errChanged = errors.New("privacy: the client's data changed meanwhile")
)

// eraseTries is how often an erase starts over when it meets another write. Each time, that
// write has been committed, so a second try nearly always goes through.
const eraseTries = 5

// Media is the images of the client's requests; portfolio.Service implements it.
type Media interface {
	// OpenVariant streams a variant that the caller may see, or portfolio.ErrNotFound.
	OpenVariant(ctx context.Context, p tenancy.Principal, id uuid.UUID, width int, ext string) (io.ReadCloser, storage.Object, error)
	// EraseMedia deletes the media rows in the caller's transaction and queues the deletion of
	// their files.
	EraseMedia(ctx context.Context, q *sqlc.Queries, enq rls.Enqueuer, tenantID uuid.UUID, ids []uuid.UUID) error
}

// Calendars is the artists' own calendars; calendars.Service implements it.
type Calendars interface {
	// RemoveIn queues taking the sessions' events out, in the caller's transaction, and returns
	// how many of the sessions may keep one that the app cannot reach.
	RemoveIn(ctx context.Context, q *sqlc.Queries, enq rls.Enqueuer, tenantID uuid.UUID, appointmentIDs []uuid.UUID) (left int, err error)
}

// Service exports and erases clients.
type Service struct {
	db        *rls.Runner
	media     Media
	calendars Calendars
}

// NewService returns a Service on db, which must have a job inserter (rls.Runner.WithJobs).
func NewService(db *rls.Runner, media Media, calendars Calendars) *Service {
	return &Service{db: db, media: media, calendars: calendars}
}

// person is what the studio holds of a client in rows that may not name them.
type person struct {
	sessions []sqlc.ListPersonAppointmentsRow
	leads    []uuid.UUID
}

func find(ctx context.Context, q *sqlc.Queries, clientID uuid.UUID) (person, error) {
	sessions, err := q.ListPersonAppointments(ctx, clientID)
	if err != nil {
		return person{}, err
	}
	leads, err := q.ListPersonIntakes(ctx, clientID)
	return person{sessions: sessions, leads: leads}, err
}

func (p person) sessionIDs() []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(p.sessions))
	for _, s := range p.sessions {
		ids = append(ids, s.ID)
	}
	return ids
}

func (p person) artists() []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(p.sessions))
	for _, s := range p.sessions {
		ids = append(ids, s.ArtistUserID)
	}
	return ids
}

// Export returns the client's data as a zip: data.json, and their images as the console shows
// them, never the originals, which may say where they were taken. It is built in memory, so that
// a file that cannot be read is an error and not half a download.
func (s *Service) Export(ctx context.Context, p tenancy.Principal, clientID uuid.UUID) ([]byte, error) {
	if p.Role != "owner" {
		return nil, ErrOwnerOnly
	}
	var (
		data   []byte
		images []sqlc.ListPersonImagesRow
	)
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		theirs, err := find(ctx, q, clientID)
		if err != nil {
			return err
		}
		if data, err = q.ExportPerson(ctx, sqlc.ExportPersonParams{
			ClientID: clientID, AppointmentIds: theirs.sessionIDs(), IntakeIds: theirs.leads,
		}); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		images, err = q.ListPersonImages(ctx, theirs.leads)
		return err
	})
	if err != nil {
		return nil, wrap("export", err)
	}

	var out, indented bytes.Buffer
	if err := json.Indent(&indented, data, "", "  "); err != nil {
		return nil, wrap("export", err)
	}
	z := zip.NewWriter(&out)
	w, err := z.Create("data.json")
	if err == nil {
		_, err = w.Write(indented.Bytes())
	}
	for _, img := range images {
		if err == nil {
			err = s.addImage(ctx, z, p, img)
		}
	}
	if err == nil {
		err = z.Close()
	}
	if err != nil {
		return nil, wrap("export", err)
	}
	slog.InfoContext(ctx, "client exported", "tenant_id", p.TenantID, "client_id", clientID, "user_id", p.UserID, "images", len(images))
	return out.Bytes(), nil
}

// addImage writes the largest variant of img to z. One whose file is gone is left out: it would
// otherwise keep the client from ever getting the rest.
func (s *Service) addImage(ctx context.Context, z *zip.Writer, p tenancy.Principal, img sqlc.ListPersonImagesRow) error {
	rc, _, err := s.media.OpenVariant(ctx, p, img.ID, int(slices.Max(img.Widths)), img.Format)
	if errors.Is(err, portfolio.ErrNotFound) {
		slog.WarnContext(ctx, "client export without an image", "tenant_id", p.TenantID, "media_id", img.ID)
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	// Stored as it is: a JPEG or PNG does not get smaller.
	w, err := z.CreateHeader(&zip.FileHeader{Name: "images/" + img.ID.String() + "." + img.Format, Method: zip.Store})
	if err != nil {
		return err
	}
	_, err = io.Copy(w, rc)
	return err
}

// Erased is what became of an erase.
type Erased struct {
	// CalendarEventsLeft is how many of the sessions may still be in an artist's own calendar.
	CalendarEventsLeft int
}

// Erase deletes the client and everything about them, past sessions and amounts included (the
// owner's decision of 2026-12-28), in one transaction. It starts over when another write gets in
// between, or when Postgres ends it as a deadlock: the reminders' tick takes no agenda, so
// nothing keeps the two apart.
func (s *Service) Erase(ctx context.Context, p tenancy.Principal, clientID uuid.UUID) (Erased, error) {
	if p.Role != "owner" {
		return Erased{}, ErrOwnerOnly
	}
	for try := 1; ; try++ {
		out, err := s.eraseOnce(ctx, p, clientID)
		if err == nil {
			return out, nil
		}
		if try == eraseTries || !errors.Is(err, errChanged) && !isDeadlock(err) {
			return Erased{}, wrap("erase", err)
		}
	}
}

// eraseOnce is one try. It runs as the system, the only role that may delete a session, on the
// studio of the caller.
//
// It holds what it deletes in the order every other write takes them: the artists' agendas, the
// sessions, the leads and then the client. Holding the client keeps out whatever would be stored
// as theirs, for its foreign key waits. So what is found after that is all there is, and if it is
// not what is held, the try is given up: taking the rest now would break the order.
func (s *Service) eraseOnce(ctx context.Context, p tenancy.Principal, clientID uuid.UUID) (Erased, error) {
	var (
		out    Erased
		theirs person
		images []uuid.UUID
	)
	err := s.db.WithTenantJobs(ctx, rls.System(p.TenantID), func(q *sqlc.Queries, enq rls.Enqueuer) error {
		var err error
		if theirs, err = find(ctx, q, clientID); err != nil {
			return err
		}
		sessions := theirs.sessionIDs()
		if err := agenda.LockArtists(ctx, q, p.TenantID, theirs.artists()...); err != nil {
			return err
		}
		if err := q.LockAppointments(ctx, sessions); err != nil {
			return err
		}
		if err := q.LockIntakes(ctx, theirs.leads); err != nil {
			return err
		}
		if _, err := q.LockClient(ctx, clientID); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		held, err := find(ctx, q, clientID)
		if err != nil {
			return err
		}
		if !slices.Equal(held.sessions, theirs.sessions) || !slices.Equal(held.leads, theirs.leads) {
			return errChanged
		}

		// What only the rows to be deleted can tell: where their events and their images are.
		if out.CalendarEventsLeft, err = s.calendars.RemoveIn(ctx, q, enq, p.TenantID, sessions); err != nil {
			return err
		}
		images = nil
		for _, lead := range theirs.leads {
			uploads, err := q.ListIntakeUploads(ctx, lead)
			if err != nil {
				return err
			}
			images = append(images, uploads...)
		}

		if err := exactly(len(sessions), "sessions")(q.DeleteAppointments(ctx, sessions)); err != nil {
			return err
		}
		if err := exactly(len(theirs.leads), "leads")(q.DeleteIntakes(ctx, theirs.leads)); err != nil {
			return err
		}
		if _, err := q.DeletePersonHandleVotes(ctx, clientID); err != nil {
			return err
		}
		if err := q.ForgetReferrer(ctx, &clientID); err != nil {
			return err
		}
		if err := exactly(1, "clients")(q.DeleteClient(ctx, clientID)); err != nil {
			return err
		}
		return s.media.EraseMedia(ctx, q, enq, p.TenantID, images)
	})
	if err != nil {
		return Erased{}, err
	}
	// Nothing tells who the client was, the log included.
	slog.InfoContext(ctx, "client erased", "tenant_id", p.TenantID, "client_id", clientID, "user_id", p.UserID,
		"sessions", len(theirs.sessions), "leads", len(theirs.leads), "images", len(images), "calendar_events_left", out.CalendarEventsLeft)
	return out, nil
}

// exactly refuses a deletion of any other number of rows than want. A policy that hides a row
// from a DELETE gives no error, and an erase that left something must not say it is done.
func exactly(want int, what string) func(n int64, err error) error {
	return func(n int64, err error) error {
		if err == nil && n != int64(want) {
			return fmt.Errorf("deleted %d %s, not the %d that are held", n, what, want)
		}
		return err
	}
}

func isDeadlock(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "40P01"
}

// wrap returns the service's own errors as they are and adds context to the rest.
func wrap(op string, err error) error {
	if err == nil || errors.Is(err, ErrNotFound) || errors.Is(err, ErrOwnerOnly) {
		return err
	}
	return fmt.Errorf("privacy: %s: %w", op, err)
}
