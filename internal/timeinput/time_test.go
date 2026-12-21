package timeinput_test

import (
	"testing"
	"time"

	"github.com/maxtanforge/go-frame/internal/timeinput"
	"github.com/stretchr/testify/require"
)

func TestDeclaredTimeFormats(t *testing.T) {
	for _, tc := range []struct {
		name, text, invalid string
	}{
		{"date", "2024-02-29", "2023-02-29"},
		{"datetime", "2026-01-02 03:04:05", "2026-01-02"},
		{"rfc3339", "2026-01-02T03:04:05Z", "2026-01-02T03:04:05"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			layout, ok := timeinput.Layout(tc.name)
			require.True(t, ok)
			got, ok := timeinput.Parse(tc.text, layout, nil)
			require.True(t, ok)
			require.Equal(t, tc.text, got.UTC().Format(layout))
			_, ok = timeinput.Parse(tc.invalid, layout, nil)
			require.False(t, ok)
		})
	}
	_, ok := timeinput.Layout("unknown")
	require.False(t, ok)
}

func TestMillisBounds(t *testing.T) {
	for _, tc := range []struct {
		text  string
		valid bool
	}{
		{"-62135596800001", false},
		{"-62135596800000", true},
		{"253402300799999", true},
		{"253402300800000", false},
		{"2026-01-01", false},
	} {
		_, ok := timeinput.Parse(tc.text, "", time.UTC)
		require.Equal(t, tc.valid, ok, tc.text)
	}
}
