package startup

import (
	"bytes"
	"context"
	"log/slog"
	"path/filepath"
	"testing"

	appconfig "github.com/maxtanforge/go-frame/app/config"
	"github.com/stretchr/testify/require"
)

func TestRunCancellationBeforeLoggerOpen(t *testing.T) {
	for _, phase := range []string{"load", "logging"} {
		t.Run(phase, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			cfg := appconfig.Defaults()
			cfg.Log.Output = "file"
			cfg.Log.Dir = filepath.Join(t.TempDir(), "logs")
			var fallback bytes.Buffer
			var logging, ran bool
			err := Run(ctx, RunOptions[appconfig.Config]{
				Load: func() (appconfig.Config, error) {
					if phase == "load" {
						cancel()
					}
					return cfg, nil
				},
				Logging: func(c appconfig.Config) LogSettings {
					logging = true
					cancel()
					return LogSettings{Service: c.Service, Log: c.Log}
				},
				Run: func(context.Context, appconfig.Config, *slog.Logger) error {
					ran = true
					return nil
				},
				Fallback: slog.New(slog.NewJSONHandler(&fallback, nil)),
			})
			require.False(t, ran)
			require.Equal(t, phase == "logging", logging)
			require.ErrorIs(t, err, context.Canceled)
			require.NoDirExists(t, cfg.Log.Dir)
			require.Equal(t, 1, bytes.Count(fallback.Bytes(), []byte(`"level":"ERROR"`)))
		})
	}
}
