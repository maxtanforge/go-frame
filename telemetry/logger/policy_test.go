package logger

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maxtanforge/go-frame/telemetry/redact"
)

func TestPolicyFormats(t *testing.T) {
	p, err := redact.New(redact.Rule{Path: "profile.contact", Suffix: 2}, redact.Rule{Path: "internal", Drop: true}, redact.Rule{Path: "panic", Mask: func(string) string { panic("secret") }})
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"json", "console", "sls"} {
		var buf bytes.Buffer
		l := slog.New(buildHandler(Options{Format: format, Redaction: p}, &buf))
		nested := map[string]any{"pass_word": "private", "internal": "private", "panic": "private", "keep": "ok"}
		l.WithGroup("profile").With("contact", "private42").Info("test", "nested", nested, slog.Group("group", "password", "private"))
		if s := buf.String(); strings.Contains(s, "private") || strings.Contains(s, "internal") || !strings.Contains(s, "***42") || !strings.Contains(s, "keep") || nested["pass_word"] != "private" {
			t.Errorf("%s: %s", format, s)
		}
	}
}
func TestSplitFiles(t *testing.T) {
	dir := t.TempDir()
	file := func(name string) *FileOptions { return &FileOptions{Path: filepath.Join(dir, name)} }
	if _, err := Open(RuntimeOptions{File: file("app"), OperationFile: file("app")}); err == nil {
		t.Fatal("duplicate path accepted")
	}
	r, err := Open(RuntimeOptions{Options: Options{Format: "json"}, File: file("app"), OperationFile: file("operations"), AccessFile: file("requests")})
	if err != nil {
		t.Fatal(err)
	}
	r.Logger().Info("general")
	r.Logger().Info("GET", "kind", "access")
	r.Logger().With("kind", "operation").Info("export")
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"app": "general", "operations": "export", "requests": "GET"} {
		data, err := os.ReadFile(file(name).Path)
		if err != nil || !strings.Contains(string(data), want) || bytes.Count(data, []byte("\n")) != 1 {
			t.Fatalf("%s: %s %v", name, data, err)
		}
	}
}
func TestTimedRotation(t *testing.T) {
	for _, interval := range []string{"daily", "hourly"} {
		no, zero := false, 0
		opts := FileOptions{Path: filepath.Join(t.TempDir(), "logs"), Interval: interval, Compress: &no, MaxAgeDays: &zero, Timezone: "Asia/Shanghai"}
		now := time.Date(2026, 1, 1, 15, 59, 0, 0, time.UTC)
		open := func() *fileWriter {
			w, err := openFile(opts)
			if err != nil {
				t.Fatal(err)
			}
			w.now = func() time.Time { return now }
			return w
		}
		w := open()
		write := func() {
			if _, err := w.Write([]byte("x")); err != nil {
				t.Fatal(err)
			}
		}
		write()
		if err := w.close(); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(opts.Path, now, now); err != nil {
			t.Fatal(err)
		}
		now = now.Add(time.Minute)
		w = open()
		w.max = 1
		write()
		w.max = 10
		now = now.Add(-time.Hour)
		write()
		now = now.Add(time.Hour)
		write()
		now = now.Add(time.Hour)
		write()
		if err := w.close(); err != nil {
			t.Fatal(err)
		}
		list, err := os.ReadDir(filepath.Dir(opts.Path))
		want := 2
		if interval == "hourly" {
			want = 3
		}
		if err != nil || len(list) != want {
			t.Errorf("%s: %v %v", interval, list, err)
		}
	}
}

func TestCategoryMaskRunsOnceBeforeFanout(t *testing.T) {
	calls := 0
	policy, err := redact.New(redact.Rule{Path: "kind", Drop: true}, redact.Rule{Path: "profile.contact", Mask: func(string) string { calls++; return "masked" }})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	file := func(name string) *FileOptions { return &FileOptions{Path: filepath.Join(dir, name)} }
	r, err := Open(RuntimeOptions{Options: Options{Format: "json", Redaction: policy}, File: file("main"), OperationFile: file("operation"), AccessFile: file("access")})
	if err != nil {
		t.Fatal(err)
	}
	r.Logger().With("kind", "operation").WithGroup("profile").With("contact", "private").Info("bound", "kind", "access")
	r.Logger().Info("request", "kind", "access")
	if err = r.Close(); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Errorf("mask called %d times, want once", calls)
	}
	for name, want := range map[string]string{"operation": "masked", "access": "request"} {
		data, err := os.ReadFile(file(name).Path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), want) || strings.Contains(string(data), "private") || strings.Contains(string(data), `"kind"`) {
			t.Errorf("unexpected %s output: %s", name, data)
		}
	}
}

func TestReopenRemovesOnlyOwnedEmptyReservations(t *testing.T) {
	dir := t.TempDir()
	stale := filepath.Join(dir, ".service.log.logger-reserve-145")
	other := filepath.Join(dir, ".other.log.logger-reserve-145")
	occupied := filepath.Join(dir, ".service.log.logger-reserve-999")
	for path, value := range map[string]string{stale: "", other: "", occupied: "keep"} {
		if err := os.WriteFile(path, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	r, err := Open(RuntimeOptions{File: &FileOptions{Path: filepath.Join(dir, "service.log")}})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("stale reservation left: %v", err)
	}
	for _, path := range []string{other, occupied} {
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
}
