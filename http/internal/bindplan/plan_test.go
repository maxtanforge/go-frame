package bindplan_test

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/maxtanforge/go-frame/http/internal/bindplan"
	"github.com/maxtanforge/go-frame/http/request"
	"github.com/maxtanforge/go-frame/validation"
	"github.com/maxtanforge/go-frame/validation/tags"
	"github.com/stretchr/testify/require"
)

func TestPrepareUsesResolvedDefaultsAndLimits(t *testing.T) {
	type body struct {
		Date time.Time `json:"date" d:"2024-02-29"`
	}
	type edit struct{ Body body }
	calls := 0
	limits := request.Options{Source: request.JSON, MaxFields: 1}.WithInput(func(request.Source, reflect.StructField) request.InputRule {
		calls++
		return request.InputRule{Input: "time=date"}
	})
	schema, err := request.Prepare[body](limits)
	require.NoError(t, err)
	_, err = bindplan.Prepare(reflect.TypeFor[body](), schema.Schema, "", limits, tags.Options{})
	require.NoError(t, err)
	_, err = bindplan.Prepare(reflect.TypeFor[edit](), schema.Schema, "Body", limits, tags.Options{})
	require.ErrorIs(t, err, validation.ErrSchema)
	_, err = bindplan.Prepare(reflect.TypeFor[edit](), schema.Schema, "Body", limits, tags.Options{MaxFields: 2})
	require.NoError(t, err)
	require.Equal(t, 1, calls)
}

func TestSplitIssuesPreservesPrivateAndTerminalErrors(t *testing.T) {
	public := validation.NewErrors(validation.Issue{Code: "type", Message: "invalid"})
	issues, err := bindplan.SplitIssues(public)
	require.NoError(t, err)
	require.Same(t, public, issues)
	for _, failure := range []error{
		fmt.Errorf("wrapped: %w", public),
		errors.Join(public, validation.ErrLimit),
		validation.NewErrors(validation.Issue{Code: ""}),
	} {
		issues, err := bindplan.SplitIssues(failure)
		require.Nil(t, issues)
		require.Same(t, failure, err)
	}
	_, err = bindplan.SplitIssues((*validation.Errors)(nil))
	require.ErrorIs(t, err, validation.ErrSchema)
}
