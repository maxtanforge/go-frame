package token

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/auth/principal"
)

// An invalid principal is a caller bug on the issuing side, not a rejected
// credential: it must stay an operational error rather than map to a 401.
func TestIssueRejectsInvalidPrincipalAsOperationalError(t *testing.T) {
	issuer, _, _ := fixture(t)
	_, err := issuer.Issue(context.Background(), principal.Principal{ID: strings.Repeat("a", 129)})
	if err == nil || errors.Is(err, ErrInvalid) || errors.Is(err, principal.ErrUnauthenticated) {
		t.Fatalf("invalid principal must be an operational error, got %v", err)
	}
}
