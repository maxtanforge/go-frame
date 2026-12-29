// Package modelreuse shows how a directory can share inputs and public fields
// without sharing write permissions or publishing a persistence record.
package modelreuse

import (
	"time"

	"github.com/maxtanforge/go-frame/convert"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/ptr"
)

// MemberInput contains the complete set of fields editable in both operations.
type MemberInput struct {
	Name string `json:"name" v:"required"`
	Team string `json:"team" v:"required"`
}

// CreateRequest leaves ID and ownership to the service.
type CreateRequest struct {
	router.Meta `method:"POST" path:"/members" operationId:"member.create"`
	MemberInput
}

// ReplaceRequest gets the ID separately from the request body.
type ReplaceRequest struct {
	router.Meta `method:"PUT" path:"/members/{id}" operationId:"member.replace"`
	ID          string `path:"id"`
	Body        MemberInput
}

// Change is also accepted from non-HTTP callers.
type Change struct {
	Name string
	Team string
}

// Change uses a compile-time conversion. Changing either layout requires review.
func (in MemberInput) Change() Change { return Change(in) }

// Member contains both public and restricted data.
type Member struct {
	ID, Name, TeamName string
	JoinedAt           *time.Time
	Owner, Email       string
}

// Summary lists only directory fields.
type Summary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Team string `json:"team" convert:"TeamName"`
}

// Detail adds a contact address for an authorized caller.
type Detail struct {
	Summary
	JoinedAt *respond.MillisTime `json:"joined_at,omitempty"`
	Email    string              `json:"email"`
}

// Directory converts only the records already visible to this caller.
func Directory(rows []Member) ([]Summary, error) { return convert.Slice[Summary](rows) }

// NewDetail requires prior authorization to read the contact address.
func NewDetail(row Member) (Detail, error) {
	base, err := convert.To[Summary](row)
	if err != nil {
		return Detail{}, err
	}
	joined := ptr.Map(row.JoinedAt, func(t time.Time) respond.MillisTime { return respond.MillisTime(t) })
	return Detail{Summary: base, Email: row.Email, JoinedAt: joined}, nil
}
