package reload

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

func TestUpdateCancellationSkipsLaterStages(t *testing.T) {
	for _, phase := range []string{"validate", "diff", "prepare"} {
		t.Run(phase, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var calls []string
			step := func(name string) {
				calls = append(calls, name)
				if phase == name {
					cancel()
				}
			}
			m, err := New(1, Options[int]{
				Clone: func(v int) int { return v },
				Validate: func(v int) error {
					if v != 1 {
						step("validate")
					}
					return nil
				},
				Diff: func(int, int) []string { step("diff"); return []string{"level"} },
				Prepare: func(int, int) (func(), error) {
					step("prepare")
					return func() { step("commit") }, nil
				},
			})
			require.NoError(t, err)
			got, paths, err := m.Update(ctx, 2)
			require.ErrorIs(t, err, context.Canceled)
			require.Nil(t, paths)
			require.Equal(t, Snapshot[int]{Version: 1, Value: 1}, got)
			require.Equal(t, phase, calls[len(calls)-1])

			calls = nil
			got, paths, err = m.Update(t.Context(), 3)
			require.NoError(t, err)
			require.Equal(t, Snapshot[int]{Version: 2, Value: 3}, got)
			require.Equal(t, []string{"level"}, paths)
			require.Equal(t, []string{"validate", "diff", "prepare", "commit"}, calls)
		})
	}
}

type delayedDeadline struct {
	context.Context
	at time.Time
}

func (c delayedDeadline) Deadline() (time.Time, bool) { return c.at, true }

func TestUpdateExpiredBeforeCommit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := delayedDeadline{t.Context(), time.Now().Add(time.Second)}
		prepared, committed := 0, 0
		m, err := New(1, Options[int]{
			Clone:    func(v int) int { return v },
			Validate: func(int) error { return nil },
			Prepare: func(int, int) (func(), error) {
				prepared++
				time.Sleep(time.Second)
				return func() { committed++ }, nil
			},
		})
		require.NoError(t, err)
		for range 2 {
			got, paths, err := m.Update(ctx, 2)
			require.ErrorIs(t, err, context.DeadlineExceeded)
			require.Nil(t, paths)
			require.Equal(t, Snapshot[int]{Version: 1, Value: 1}, got)
		}
		require.Equal(t, 1, prepared)
		require.Zero(t, committed)
	})
}
