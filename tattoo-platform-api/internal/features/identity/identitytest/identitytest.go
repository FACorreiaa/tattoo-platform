// Package identitytest signs users in for other features' handler tests.
package identitytest

import (
	"context"
	"regexp"
	"testing"

	"github.com/riverqueue/river"

	"tt-platform-api/internal/features/identity"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/testdb"
)

var tokenInLink = regexp.MustCompile(`/auth/verify\?token=([A-Za-z0-9_-]+)`)

// SignIn signs email in through svc and returns the raw session token. svc must send to
// outbox and run on d's runtime pool with an inserter (jobstest.Runner). It asks for a
// link, works the job that sends it, and follows the link in the latest message to email.
func SignIn(t testing.TB, d testdb.DB, svc *identity.Service, outbox *mailer.Outbox, email string) string {
	t.Helper()
	ctx := context.Background()
	if err := svc.RequestLink(ctx, email, "", ""); err != nil {
		t.Fatal(err)
	}
	w := river.NewWorkers()
	svc.AddWorkers(w)
	jobstest.WorkAvailable(t, d.Runtime, w)
	m, ok := outbox.Latest(email)
	if !ok {
		t.Fatalf("no sign-in link to %s", email)
	}
	match := tokenInLink.FindStringSubmatch(m.Text)
	if match == nil {
		t.Fatalf("no link in %q", m.Text)
	}
	raw, err := svc.VerifyLink(ctx, match[1])
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
