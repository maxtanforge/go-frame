package startup_test

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	appconfig "github.com/maxtanforge/go-frame/app/config"
	"github.com/maxtanforge/go-frame/app/startup"
	"github.com/maxtanforge/go-frame/telemetry/redact"
	"github.com/stretchr/testify/require"
)

func TestRunProtectsEveryLogFile(t *testing.T) {
	p, err := redact.New(redact.Rule{Path: "customer"})
	require.NoError(t, err)
	c := appconfig.Defaults()
	c.Log.Dir = t.TempDir()
	c.Log.Split = true
	c.Log.Output = "file"
	c.Log.Format = "json"
	cfg := startup.LogSettings{Service: c.Service, Log: c.Log, Redaction: p}
	err = startup.Run(t.Context(), startup.RunOptions[startup.LogSettings]{
		Load:    func() (startup.LogSettings, error) { return cfg, nil },
		Logging: func(s startup.LogSettings) startup.LogSettings { return s },
		Run: func(_ context.Context, _ startup.LogSettings, lg *slog.Logger) error {
			for _, kind := range []string{"service", "access", "operation"} {
				lg.Info("sample-"+kind, "kind", kind, "customer", "private-value")
			}
			return nil
		},
	})
	require.NoError(t, err)
	for _, kind := range []string{"service", "access", "operation"} {
		data, err := os.ReadFile(filepath.Join(c.Log.Dir, c.Service.InstanceID, kind+".log"))
		require.NoError(t, err)
		require.Contains(t, string(data), "sample-"+kind)
		require.NotContains(t, string(data), "private-value")
		require.Contains(t, string(data), "***")
	}
}
