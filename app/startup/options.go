// Package startup owns process loading diagnostics and the optional logger runtime.
package startup

import (
	"path/filepath"

	appconfig "github.com/maxtanforge/go-frame/app/config"
	"github.com/maxtanforge/go-frame/config"
	"github.com/maxtanforge/go-frame/telemetry/logger"
	"github.com/maxtanforge/go-frame/telemetry/redact"
)

// LogSettings contains only the deployment components required by logging.
type LogSettings struct {
	Service   appconfig.ServiceConfig
	Log       appconfig.LogConfig
	Redaction *redact.Policy // Optional application policy, shared with the operation recorder.
}

// LoggerOptions validates and maps logging settings without opening files.
// File output is always isolated by instance. The operator owns the log root.
func LoggerOptions(c LogSettings) (logger.RuntimeOptions, error) {
	if err := c.Service.Validate(); err != nil {
		return logger.RuntimeOptions{}, config.PrefixValidation("service", err)
	}
	if err := c.Log.Validate(); err != nil {
		return logger.RuntimeOptions{}, config.PrefixValidation("log", err)
	}
	opts := logger.RuntimeOptions{Options: logger.Options{
		Redaction: c.Redaction, Format: c.Log.Format, Level: c.Log.Level, AddSource: c.Log.Format == "json",
		Environment: c.Service.Env, Timezone: c.Log.Timezone,
	}}
	if c.Log.Output == "stdout" {
		return opts, nil
	}
	m, err := c.Service.Metadata()
	if err != nil {
		return logger.RuntimeOptions{}, err
	}
	path, err := m.LogPath(c.Log.Dir)
	if err != nil {
		return logger.RuntimeOptions{}, err
	}
	opts.Stdout = c.Log.Output == "both"
	opts.File = &logger.FileOptions{
		Interval: c.Log.Interval,
		Path:     path, MaxSizeMB: c.Log.MaxSizeMB, MaxBackups: &c.Log.MaxBackups,
		MaxAgeDays: &c.Log.MaxAgeDays, Compress: &c.Log.Compress, Timezone: c.Log.Timezone,
	}
	if c.Log.Split {
		category := func(name string) *logger.FileOptions {
			options := *opts.File
			options.Path = filepath.Join(filepath.Dir(path), name)
			return &options
		}
		opts.AccessFile = category("access.log")
		opts.OperationFile = category("operation.log")
	}
	return opts, nil
}
