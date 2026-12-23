package intake

import (
	"slices"

	"github.com/google/uuid"
)

// The codes of the studio's hard no's, which a refused submit answers with.
const (
	CodeDeclinedStyle        = "declined_style"
	CodeDeclinedPlacement    = "declined_placement"
	CodeDeclinedCoverUp      = "declined_cover_up"
	CodeDeclinedBelowMinimum = "declined_below_minimum"
)

// Request is what Decline judges: the submitted fields, or a model's tool arguments.
type Request struct {
	StyleID        *uuid.UUID
	Zone           string
	CoverUp        bool
	BudgetMaxCents *int32 // nil = "ainda não sei"
}

// Decline returns the first hard no the request meets, in the order style, placement,
// cover-up, budget; declined is false when none applies.
func Decline(r Rules, req Request) (code string, declined bool) {
	switch {
	case req.StyleID != nil && slices.Contains(r.ExcludedStyleIDs, *req.StyleID):
		return CodeDeclinedStyle, true
	case slices.Contains(r.ExcludedZones, req.Zone):
		return CodeDeclinedPlacement, true
	case req.CoverUp && !r.AcceptsCoverUps:
		return CodeDeclinedCoverUp, true
	case req.BudgetMaxCents != nil && *req.BudgetMaxCents < r.MinSessionCents:
		return CodeDeclinedBelowMinimum, true
	}
	return "", false
}
