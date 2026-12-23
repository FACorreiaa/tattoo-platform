package intake

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/keyset"
	"tt-platform-api/internal/platform/media"
	"tt-platform-api/internal/platform/rls"
)

// The pages of the inbox (operation listIntakes).
const (
	defaultPage = 20
	maxPage     = 50
	// cursorPrefix keeps another list's cursor out of the inbox.
	cursorPrefix = "i"
)

// The statuses of a lead.
const (
	statusNew      = "new"
	statusReplied  = "replied"
	statusBooked   = "booked"
	statusArchived = "archived"
)

// The states of an upload once it is settled: its variants can be shown, or never will be.
const (
	stateReady  = "ready"
	stateFailed = "failed"
)

// nextStatuses are the statuses a lead may move to from each (planning ruling 13).
var nextStatuses = map[string][]string{
	statusNew:      {statusReplied, statusBooked, statusArchived},
	statusReplied:  {statusBooked, statusArchived},
	statusBooked:   {statusArchived},
	statusArchived: {statusNew},
}

var (
	// ErrIntakeNotFound is a lead the studio does not have.
	ErrIntakeNotFound = errors.New("intake: no such lead")
	// ErrInvalidTransition is a status the lead cannot move to from the one it has.
	ErrInvalidTransition = errors.New("intake: invalid status transition")
	// ErrIntakeHasClient is a lead that is not erased by itself: it belongs to a client.
	ErrIntakeHasClient = errors.New("intake: the lead has a client")
	// ErrInvalidCursor is a cursor that is not one of the inbox's.
	ErrInvalidCursor = errors.New("intake: invalid cursor")
)

// list is a page of the studio's leads, newest first, in status ("" is every status), with
// the count of all its leads by status.
func (s *Service) list(ctx context.Context, p tenancy.Principal, status, cursor string, limit int) (api.IntakeList, error) {
	if limit <= 0 {
		limit = defaultPage
	}
	limit = min(limit, maxPage)
	// One row more than the page says whether there is a next one.
	params := sqlc.ListIntakesParams{Status: optional(status), RowLimit: int32(limit + 1)} //nolint:gosec // at most 51
	if cursor != "" {
		at, id, ok := keyset.Decode(cursor, cursorPrefix)
		if !ok {
			return api.IntakeList{}, ErrInvalidCursor
		}
		params.AfterCreatedAt, params.AfterID = &at, &id
	}
	out := api.IntakeList{Items: []api.IntakeSummary{}}
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		counts, err := q.CountIntakesByStatus(ctx)
		if err != nil {
			return err
		}
		for _, c := range counts {
			switch c.Status {
			case statusNew:
				out.Counts.New = int(c.Count)
			case statusReplied:
				out.Counts.Replied = int(c.Count)
			case statusBooked:
				out.Counts.Booked = int(c.Count)
			case statusArchived:
				out.Counts.Archived = int(c.Count)
			}
		}
		rows, err := q.ListIntakes(ctx, params)
		if err != nil {
			return err
		}
		if len(rows) > limit {
			rows = rows[:limit]
			last := rows[limit-1].Intake
			next := keyset.Encode(cursorPrefix, last.CreatedAt, last.ID)
			out.NextCursor = &next
		}
		ids := make([]uuid.UUID, len(rows))
		for i := range rows {
			ids[i] = rows[i].Intake.ID
		}
		images, err := q.ListIntakeThumbnails(ctx, ids)
		if err != nil {
			return err
		}
		thumbnails := make(map[uuid.UUID]*api.MediaRef, len(images))
		for i := range images {
			m := &images[i]
			ref := mediaRef(m.MediaID, m.Width, m.Height, m.Widths, m.VariantWidths, m.VariantHeights, m.VariantFormat)
			thumbnails[m.IntakeID] = &ref
		}
		for i := range rows {
			in := &rows[i].Intake
			out.Items = append(out.Items, api.IntakeSummary{
				Id: in.ID, Status: api.IntakeStatus(in.Status), Name: firstSet(in.Name, rows[i].ClientName),
				StyleName: rows[i].StyleName, Zone: api.Zone(in.Zone), WidthCm: cmFloat(in.WidthCm),
				CreatedAt: in.CreatedAt, Thumbnail: thumbnails[in.ID],
			})
		}
		return nil
	})
	if err != nil {
		return api.IntakeList{}, fmt.Errorf("intake: list: %w", err)
	}
	return out, nil
}

// get is one lead with the quote that answers it.
func (s *Service) get(ctx context.Context, p tenancy.Principal, id uuid.UUID) (api.Intake, error) {
	var out api.Intake
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		var err error
		out, err = detail(ctx, q, p.TenantID, id)
		return err
	})
	if err != nil {
		return api.Intake{}, fmt.Errorf("intake: get: %w", err)
	}
	return out, nil
}

// setStatus moves a lead to status, one of the four, and returns it. The status it has
// already changes nothing. The move is conditional on the status read, so of two moves at
// once the second is refused, unless both wanted the same.
func (s *Service) setStatus(ctx context.Context, p tenancy.Principal, id uuid.UUID, status string) (api.Intake, error) {
	var out api.Intake
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		row, err := getIntake(ctx, q, id)
		if err != nil {
			return err
		}
		if from := row.Intake.Status; from != status {
			if !slices.Contains(nextStatuses[from], status) {
				return ErrInvalidTransition
			}
			_, err := q.SetIntakeStatus(ctx, sqlc.SetIntakeStatusParams{ID: id, FromStatus: from, ToStatus: status})
			if errors.Is(err, pgx.ErrNoRows) {
				// Someone else moved it between the read and the write.
				now, err := getIntake(ctx, q, id)
				if err != nil {
					return err
				}
				if now.Intake.Status != status {
					return ErrInvalidTransition
				}
			} else if err != nil {
				return err
			}
		}
		out, err = detail(ctx, q, p.TenantID, id)
		return err
	})
	if err != nil {
		return api.Intake{}, fmt.Errorf("intake: set status: %w", err)
	}
	return out, nil
}

// convert makes the lead's sender a client (planning ruling 12), in one transaction that
// holds the lead: of two conversions at once the second finds the first's client. A client
// with the lead's email, else phone, else handle is linked as it is; failing that one is
// created, assigned to p as clients.Create assigns it.
func (s *Service) convert(ctx context.Context, p tenancy.Principal, id uuid.UUID) (api.IntakeConversion, error) {
	var out api.IntakeConversion
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		lead, err := q.LockIntake(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrIntakeNotFound
		}
		if err != nil {
			return err
		}
		if lead.ClientID != nil {
			out.ClientId = *lead.ClientID
			return nil
		}
		contacts := sqlc.FindClientByContactParams{
			Email: lead.Email, PhoneE164: lead.PhoneE164, InstagramHandle: lead.InstagramHandle,
		}
		client, err := q.FindClientByContact(ctx, contacts)
		if errors.Is(err, pgx.ErrNoRows) {
			client, err = q.CreateClientFromIntake(ctx, sqlc.CreateClientFromIntakeParams{
				TenantID: p.TenantID, Name: firstSet(lead.Name, nil), Email: lead.Email, PhoneE164: lead.PhoneE164,
				InstagramHandle: lead.InstagramHandle, Locale: &lead.Locale, Source: lead.Source,
			})
			switch {
			case errors.Is(err, pgx.ErrNoRows):
				// The email was taken since we looked: that client is the match.
				client, err = q.FindClientByContact(ctx, contacts)
			case err == nil:
				out.Created = true
				if p.Role != string(rls.RoleAssistant) {
					err = q.AddClientArtist(ctx, sqlc.AddClientArtistParams{TenantID: p.TenantID, ClientID: client.ID, UserID: p.UserID})
				}
			}
		}
		if err != nil {
			return err
		}
		out.ClientId = client.ID
		_, err = q.SetIntakeClient(ctx, sqlc.SetIntakeClientParams{ClientID: client.ID, ID: id})
		return err
	})
	if err != nil {
		return api.IntakeConversion{}, fmt.Errorf("intake: convert: %w", err)
	}
	return out, nil
}

// erase deletes a lead that has no client, whatever its status, with every image its sender
// uploaded, in one transaction that holds the lead: a conversion at once either finds it
// gone or makes the client that refuses the erasure. The images' files go in a job. Nothing
// tells who the lead was, the log included.
func (s *Service) erase(ctx context.Context, p tenancy.Principal, id uuid.UUID) error {
	images := 0
	err := s.db.WithTenantJobs(ctx, p.Scope(), func(q *sqlc.Queries, enq rls.Enqueuer) error {
		lead, err := q.LockIntake(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrIntakeNotFound
		}
		if err != nil {
			return err
		}
		if lead.ClientID != nil {
			return ErrIntakeHasClient
		}
		uploads, err := q.ListIntakeUploads(ctx, id)
		if err != nil {
			return err
		}
		n, err := q.DeleteIntake(ctx, id)
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("deleted %d rows of a locked lead", n)
		}
		images = len(uploads)
		if images == 0 {
			return nil
		}
		return s.uploads.Delete(ctx, q, enq, p.TenantID, uploads)
	})
	if err != nil {
		return fmt.Errorf("intake: erase: %w", err)
	}
	slog.InfoContext(ctx, "intake erased", "tenant_id", p.TenantID, "intake_id", id, "user_id", p.UserID, "images", images)
	return nil
}

// getIntake is the lead's row, or ErrIntakeNotFound.
func getIntake(ctx context.Context, q *sqlc.Queries, id uuid.UUID) (sqlc.GetIntakeRow, error) {
	row, err := q.GetIntake(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, ErrIntakeNotFound
	}
	return row, err
}

// detail is the lead as the console shows it. Images whose variants are not ready are left
// out; the references among them are counted.
func detail(ctx context.Context, q *sqlc.Queries, studioID, id uuid.UUID) (api.Intake, error) {
	row, err := getIntake(ctx, q, id)
	if err != nil {
		return api.Intake{}, err
	}
	in := &row.Intake
	out := api.Intake{
		Id: in.ID, Status: api.IntakeStatus(in.Status), Name: firstSet(in.Name, row.ClientName),
		Phone: in.PhoneE164, Instagram: in.InstagramHandle, Email: in.Email,
		Locale: api.ClientLocale(in.Locale), Source: (*api.ClientSource)(in.Source), ReferrerName: in.ReferrerName,
		FirstTattoo: in.FirstTattoo, CoverUp: in.CoverUp, StyleId: in.StyleID, StyleName: row.StyleName, Idea: in.Idea,
		Placement: api.IntakePlacement{View: api.BodyView(in.View), Zone: api.Zone(in.Zone), Side: api.BodySide(in.Side)},
		WidthCm:   cmFloat(in.WidthCm), BudgetMaxCents: in.BudgetMaxCents, BudgetAcknowledged: in.BudgetAcknowledged,
		PreferredDays: []api.Weekday{}, AvailabilityNote: in.AvailabilityNote, Mode: api.IntakeMode(in.Mode),
		CreatedAt: in.CreatedAt, StatusChangedAt: in.StatusChangedAt, References: []api.MediaRef{},
	}
	if in.HeightCm.Valid {
		height := cmFloat(in.HeightCm)
		out.HeightCm = &height
	}
	for _, d := range in.PreferredDays {
		out.PreferredDays = append(out.PreferredDays, api.Weekday(d))
	}
	if in.Croqui != nil {
		if err := json.Unmarshal(in.Croqui, &out.CroquiPlacement); err != nil {
			return api.Intake{}, fmt.Errorf("croqui: %w", err)
		}
	}
	if in.ClientID != nil && row.ClientName != nil {
		out.Client = &api.ClientRef{Id: *in.ClientID, Name: *row.ClientName}
	}

	assets, err := q.ListIntakeAssets(ctx, id)
	if err != nil {
		return api.Intake{}, err
	}
	for i := range assets {
		a := &assets[i]
		ref := mediaRef(a.MediaID, a.Width, a.Height, a.Widths, a.VariantWidths, a.VariantHeights, a.VariantFormat)
		switch {
		case a.Kind == assetCroqui:
			if a.State == stateReady {
				out.Croqui = &ref
			}
		case a.State == stateReady:
			out.References = append(out.References, ref)
		case a.State == stateFailed:
			out.ReferencesFailed++
		default:
			out.ReferencesProcessing++
		}
	}

	st, err := q.GetCampaignStudio(ctx, studioID) // the studio's locale
	if err != nil {
		return api.Intake{}, err
	}
	out.Quote, err = quote(st.DefaultLocale, quoteInput{
		Name: out.Name, Phone: firstSet(in.PhoneE164, row.ClientPhoneE164),
		Handle: firstSet(in.InstagramHandle, row.ClientInstagramHandle),
		Zone:   in.Zone, Width: in.WidthCm, Height: in.HeightCm, Croqui: out.Croqui != nil,
	})
	if err != nil {
		return api.Intake{}, err
	}
	return out, nil
}

// mediaRef is a ready media with its console URLs.
func mediaRef(id uuid.UUID, width, height *int32, boxes, widths, heights []int32, format *string) api.MediaRef {
	out := api.MediaRef{MediaId: id, Sources: []api.MediaSource{}}
	if width != nil && height != nil {
		out.Width, out.Height = int(*width), int(*height)
	}
	for _, v := range media.Variants(boxes, widths, heights, firstSet(format, nil)) {
		out.Sources = append(out.Sources, api.MediaSource{
			Box: v.Box, Width: v.Width, Height: v.Height, Url: media.ConsolePath(id, v.Box, v.Ext),
		})
	}
	return out
}

// firstSet is the first of the two that is set, else "".
func firstSet(a, b *string) string {
	switch {
	case a != nil:
		return *a
	case b != nil:
		return *b
	}
	return ""
}
