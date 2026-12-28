package agenda

import (
	"context"
	"errors"
	"math"
	"math/big"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/rls"
)

// The form a client fills before a session, through its private link: what they want, that they
// are 18, and that they read the studio's policies. It has no health questions, and what a client
// writes in it is in no mail, job or log.

// The limits of a form, as the CHECKs of appointment_forms.
const (
	maxFormText    = 1000       // runes, each text
	maxBudgetCents = 10_000_000 // the intake's own limit for an amount
	minWidthTenths = 10
	maxWidthTenths = 2000
	// formsPerMinute is how often one address (clientip.Caller) may send a form. Each waits for
	// the artist's agenda.
	formsPerMinute = 10
)

// The states of a session's form.
const (
	formClosed    = "closed" // the session is not confirmed, or has started
	formOpen      = "open"
	formSubmitted = "submitted" // and it can still be changed
)

var (
	// ErrFormClosed means a form for a session that is not confirmed, or has started.
	ErrFormClosed = errors.New("agenda: form closed")
	// ErrAdultRequired means the client did not say that they are 18.
	ErrAdultRequired = errors.New("agenda: adult required")
	// ErrPolicyOutdated means the policies the client accepted are not the ones in force.
	ErrPolicyOutdated = errors.New("agenda: policy outdated")
	// ErrInvalidIdea means an idea over 1000 runes or with a control character.
	ErrInvalidIdea = errors.New("agenda: invalid idea")
	// ErrInvalidDesignNotes means the same of the design.
	ErrInvalidDesignNotes = errors.New("agenda: invalid design notes")
	// ErrInvalidBudget means a budget outside 0 to 10 000 000 cents.
	ErrInvalidBudget = errors.New("agenda: invalid budget")
	// ErrInvalidPlacement means a view, a zone or a side that does not exist.
	ErrInvalidPlacement = errors.New("agenda: invalid placement")
	// ErrInvalidSize means a width outside 1 to 200 cm, or with over one decimal.
	ErrInvalidSize = errors.New("agenda: invalid size")
)

// Placement is where on the body.
type Placement struct{ View, Zone, Side string }

// FormDetails is what a client says of the tattoo; nil is what they did not say.
type FormDetails struct {
	Idea        *string
	BudgetCents *int
	Placement   *Placement
	WidthCm     *float64
	DesignNotes *string
}

// FormInput is a form as a client sends it. PolicyVersion is the policies they accepted, nil when
// they did not say.
type FormInput struct {
	Adult         bool
	PolicyVersion *int
	Details       FormDetails
}

// PublicForm is a session's form as its private link shows it. While it is closed it has no
// details.
type PublicForm struct {
	State       string
	Details     FormDetails
	SubmittedAt *time.Time // nil while the client has not sent it
	Policies    Policies
}

// SubmittedForm is a form as staff read it.
type SubmittedForm struct {
	Details       FormDetails
	PolicyVersion int
	SubmittedAt   time.Time
}

// PublicForm returns the form of the session the private link raw opens. Until the client sends
// it, it starts with what the session's lead says. It writes nothing.
func (s *Service) PublicForm(ctx context.Context, studioID uuid.UUID, raw string) (PublicForm, error) {
	var out PublicForm
	err := s.db.WithTenant(ctx, rls.System(studioID), func(q *sqlc.Queries) error {
		row, err := s.resolveLinkIn(ctx, q, raw)
		if err != nil {
			return err
		}
		if out.Policies, err = policiesIn(ctx, q); err != nil {
			return err
		}
		form, err := formIn(ctx, q, row.ID)
		if err != nil {
			return err
		}
		out.State = formState(&row, form, s.now())
		switch {
		case out.State == formClosed:
		case form != nil:
			out.Details, out.SubmittedAt = toDetails(form), &form.SubmittedAt
		case row.IntakeID != nil:
			out.Details, err = leadDetailsIn(ctx, q, *row.IntakeID)
		}
		return err
	})
	return out, wrap("public form", err)
}

// SubmitForm stores what the client of the session behind the private link raw sends, in the place
// of what they had sent. It is no change of the session: nobody is mailed and its revision stays.
func (s *Service) SubmitForm(ctx context.Context, studioID uuid.UUID, raw string, in FormInput) (PublicForm, error) {
	system := rls.System(studioID)
	var id uuid.UUID
	if err := s.db.WithTenant(ctx, system, func(q *sqlc.Queries) error {
		row, err := s.resolveLinkIn(ctx, q, raw)
		id = row.ID
		return err
	}); err != nil {
		return PublicForm{}, wrap("submit form", err)
	}
	if !in.Adult {
		return PublicForm{}, ErrAdultRequired
	}
	form, err := checkDetails(in.Details)
	if err != nil {
		return PublicForm{}, err
	}
	var out PublicForm
	err = s.change(ctx, system, id, nil, func(q *sqlc.Queries, _ rls.Enqueuer, row *sqlc.Appointment) error {
		now := s.now()
		if formState(row, nil, now) == formClosed {
			return ErrFormClosed
		}
		policies, err := policiesIn(ctx, q)
		if err != nil {
			return err
		}
		if in.PolicyVersion == nil || *in.PolicyVersion != policies.Version {
			return ErrPolicyOutdated
		}
		form.TenantID, form.AppointmentID = studioID, id
		form.SubmittedAt = now
		if !policies.empty() { // the client was shown none, so they accepted none
			form.PolicyVersion = int32(policies.Version) //nolint:gosec // it came from an int4
		}
		stored, err := q.PutAppointmentForm(ctx, form)
		out = PublicForm{State: formSubmitted, Details: toDetails(&stored), SubmittedAt: &stored.SubmittedAt, Policies: policies}
		return err
	})
	if errors.Is(err, ErrInvalidTransition) { // a request that has just expired
		err = ErrFormClosed
	}
	if err != nil {
		return PublicForm{}, wrap("submit form", err)
	}
	return out, nil
}

// AppointmentForm returns what the client sent for a session, as staff, whatever became of it;
// nil while there is nothing.
func (s *Service) AppointmentForm(ctx context.Context, p tenancy.Principal, id uuid.UUID) (*SubmittedForm, error) {
	var out *SubmittedForm
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		if _, err := q.GetAppointment(ctx, id); errors.Is(err, pgx.ErrNoRows) {
			return ErrAppointmentNotFound
		} else if err != nil {
			return err
		}
		form, err := formIn(ctx, q, id)
		if err != nil || form == nil {
			return err
		}
		out = &SubmittedForm{Details: toDetails(form), PolicyVersion: int(form.PolicyVersion), SubmittedAt: form.SubmittedAt}
		return nil
	})
	return out, wrap("appointment form", err)
}

// formIn is a session's form, nil while the client has not sent it.
func formIn(ctx context.Context, q *sqlc.Queries, appointmentID uuid.UUID) (*sqlc.AppointmentForm, error) {
	form, err := q.GetAppointmentForm(ctx, appointmentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &form, nil
}

// formState is how the form of the session a stands at now.
func formState(a *sqlc.Appointment, form *sqlc.AppointmentForm, now time.Time) string {
	switch {
	case a.Status != statusConfirmed || !now.Before(a.StartsAt):
		return formClosed
	case form == nil:
		return formOpen
	}
	return formSubmitted
}

// checkDetails is what a client says of the tattoo as it is stored. A blank text is none.
func checkDetails(in FormDetails) (sqlc.PutAppointmentFormParams, error) {
	var out sqlc.PutAppointmentFormParams
	var ok bool
	if out.Idea, ok = formText(in.Idea); !ok {
		return out, ErrInvalidIdea
	}
	if out.DesignNotes, ok = formText(in.DesignNotes); !ok {
		return out, ErrInvalidDesignNotes
	}
	if b := in.BudgetCents; b != nil {
		if *b < 0 || *b > maxBudgetCents {
			return out, ErrInvalidBudget
		}
		cents := int32(*b)
		out.BudgetCents = &cents
	}
	if p := in.Placement; p != nil {
		if !api.BodyView(p.View).Valid() || !api.Zone(p.Zone).Valid() || !api.BodySide(p.Side).Valid() {
			return out, ErrInvalidPlacement
		}
		out.View, out.Zone, out.Side = &p.View, &p.Zone, &p.Side
	}
	if in.WidthCm != nil {
		if out.WidthCm, ok = widthNumeric(*in.WidthCm); !ok {
			return out, ErrInvalidSize
		}
	}
	return out, nil
}

func formText(text *string) (*string, bool) {
	if text == nil {
		return nil, true
	}
	t, ok := lines(*text, maxFormText)
	if t == "" {
		return nil, ok
	}
	return &t, ok
}

// widthNumeric is a width in centimetres as numeric(4,1) holds it. A number with one decimal is
// the float nearest to its tenths over ten; one with more is not.
func widthNumeric(cm float64) (pgtype.Numeric, bool) {
	tenths := math.Round(cm * 10)
	if tenths/10 != cm || tenths < minWidthTenths || tenths > maxWidthTenths {
		return pgtype.Numeric{}, false
	}
	return pgtype.Numeric{Int: big.NewInt(int64(tenths)), Exp: -1, Valid: true}, true
}

// widthOf is a stored width, nil for none.
func widthOf(n pgtype.Numeric) *float64 {
	f, err := n.Float64Value()
	if err != nil || !f.Valid {
		return nil
	}
	return &f.Float64
}

func toDetails(f *sqlc.AppointmentForm) FormDetails {
	out := FormDetails{Idea: f.Idea, DesignNotes: f.DesignNotes, WidthCm: widthOf(f.WidthCm)}
	if f.BudgetCents != nil {
		cents := int(*f.BudgetCents)
		out.BudgetCents = &cents
	}
	if f.View != nil && f.Zone != nil && f.Side != nil {
		out.Placement = &Placement{View: *f.View, Zone: *f.Zone, Side: *f.Side}
	}
	return out
}

// leadDetailsIn is what a session's lead says of the tattoo. A budget over the form's own limit is
// left out: the client could not send it back.
func leadDetailsIn(ctx context.Context, q *sqlc.Queries, intakeID uuid.UUID) (FormDetails, error) {
	lead, err := q.GetLeadDetails(ctx, intakeID)
	if err != nil {
		return FormDetails{}, err
	}
	out := FormDetails{
		Idea: &lead.Idea, WidthCm: widthOf(lead.WidthCm),
		Placement: &Placement{View: lead.View, Zone: lead.Zone, Side: lead.Side},
	}
	if b := lead.BudgetMaxCents; b != nil && *b <= maxBudgetCents {
		cents := int(*b)
		out.BudgetCents = &cents
	}
	return out, nil
}
