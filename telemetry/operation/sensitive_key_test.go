package operation_test

import (
	"testing"

	"github.com/maxtanforge/go-frame/telemetry/operation"
)

func TestSensitiveKeyCoversCommonCredentialNames(t *testing.T) {
	for _, key := range []string{"password", "USER_PASSWORD", "api-key", "passwd", "db_pwd", "passcode", "private_key", "credential", "card_cvv"} {
		if !operation.SensitiveKey(key) {
			t.Errorf("accepted sensitive key %s", key)
		}
	}
	// Whole names that merely contain a credential word must stay recordable.
	for _, key := range []string{"shipping_address", "footprint", "pinned_at", "username"} {
		if operation.SensitiveKey(key) {
			t.Errorf("rejected ordinary key %s", key)
		}
	}
}
