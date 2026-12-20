// Package txcleanup shares SQL and Ent transaction cleanup error policy.
package txcleanup

import (
	"database/sql"
	"github.com/maxtanforge/go-frame/internal/errdetail"
)

// OnlyCompleted recognizes a single wrapping chain ending in sql.ErrTxDone.
// Compound errors remain diagnostic failures, even when one branch is completed.
func OnlyCompleted(err error) bool { return errdetail.Only(err, sql.ErrTxDone) }
