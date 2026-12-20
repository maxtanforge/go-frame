package health_test

import (
	"context"
	"testing"

	"github.com/maxtanforge/go-frame/health"
	"github.com/stretchr/testify/require"
)

func TestMissingReadinessContext(t *testing.T) {
	checker, err := health.New(health.Options{})
	require.NoError(t, err)
	var parent context.Context
	report := checker.Readiness(parent)
	require.Equal(t, "unavailable", report.Status)
	require.Len(t, report.Failures, 1)
	require.Error(t, report.Failures[0].Err)
	checker.SetReady(false)
	require.Equal(t, "draining", checker.Readiness(parent).Status)
}
