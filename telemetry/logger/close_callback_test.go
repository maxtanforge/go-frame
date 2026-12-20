package logger

import (
	"path/filepath"
	"testing"
	"time"
)

func TestReentrantCloseOnOutputFailure(t *testing.T) {
	for _, target := range []string{"main", "access"} {
		t.Run(target, func(t *testing.T) {
			var rt *Runtime
			entered := make(chan struct{}, 1)
			done := make(chan error, 1)
			r, err := Open(RuntimeOptions{File: &FileOptions{Path: filepath.Join(t.TempDir(), "service.log")}, AccessFile: &FileOptions{Path: filepath.Join(t.TempDir(), "access.log")}, OnError: func(error) {
				select {
				case entered <- struct{}{}:
				default:
				}
				_ = rt.Close()
			}})
			if err != nil {
				t.Fatal(err)
			}
			rt = r
			child := r
			if target == "access" {
				child = r.categories["access"]
			}
			if e := child.file.f.Close(); e != nil {
				t.Fatal(e)
			}
			go func() { done <- r.Close() }()
			select {
			case <-entered:
			case <-time.After(time.Second):
				t.Fatal("callback never fired")
			}
			select {
			case err := <-done:
				t.Log(err)
			case <-time.After(750 * time.Millisecond):
				t.Error("reentrant Close blocked")
			}
		})
	}
}

func TestRotationFailureBoundedAppend(t *testing.T) {
	dir := t.TempDir()
	r, err := Open(RuntimeOptions{File: &FileOptions{Path: filepath.Join(dir, "app.log")}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	w := r.file
	w.max = 4
	if _, err = w.Write([]byte("abcd")); err != nil {
		t.Fatal(err)
	}
	original := w.path
	w.path = filepath.Join(dir, "missing", "app.log")
	if n, e := w.Write([]byte("ef")); n != 2 || e == nil {
		t.Fatalf("expected append and rotation error: %d, %v", n, e)
	}
	if n, e := w.Write([]byte("ghi")); n != 0 || e == nil {
		t.Fatalf("soft limit exceeded: %d, %v", n, e)
	}
	w.path = original
	if w.size != 6 {
		t.Fatal(w.size)
	}
}
