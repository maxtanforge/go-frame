package respond

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"sync"
	"unicode"

	"github.com/maxtanforge/go-frame/internal/isnil"
)

// File transfers ownership of a stream on a successful return. Close must
// unblock an in-flight Read when the request is canceled.
type File struct {
	Name        string
	ContentType string
	Body        io.ReadCloser
}

// A transfer failure is distinct from a Close error after a complete body.
type incompleteFile struct{ cause error }

func (e *incompleteFile) Error() string { return e.cause.Error() }
func (e *incompleteFile) Unwrap() error { return e.cause }

// WriteFile consumes and closes f. Errors after commitment never append JSON.
func WriteFile(w http.ResponseWriter, r *http.Request, f File) (err error) {
	defer func() { err = Failure(r.Context(), "stream", err) }()
	if isnil.Check(f.Body) {
		return errors.New("respond: missing file stream")
	}
	closeBody := sync.OnceValue(f.Body.Close)
	stop := context.AfterFunc(r.Context(), func() {
		_ = closeBody() //nolint:errcheck // Deferred call retrieves the same cached close error.
	})
	defer func() {
		stop()
		if e := closeBody(); e != nil {
			err = errors.Join(err, e)
		}
	}()
	if f.Name == "" || f.Name == "." || f.Name == ".." || strings.ContainsAny(f.Name, "/\\") || strings.ContainsFunc(f.Name, unicode.IsControl) {
		return errors.New("respond: invalid file name")
	}
	if f.ContentType == "" {
		f.ContentType = "application/octet-stream"
	}
	if _, _, e := mime.ParseMediaType(f.ContentType); e != nil || strings.ContainsAny(f.ContentType, "\r\n") {
		return errors.New("respond: invalid file type")
	}
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": f.Name})
	if disposition == "" {
		return errors.New("respond: invalid file name")
	}
	if err = r.Context().Err(); err != nil {
		return err
	}
	buf := make([]byte, 32<<10)
	var n int
	for attempts := 0; attempts < 100; attempts++ {
		n, err = f.Body.Read(buf)
		if n > 0 || err != nil {
			break
		}
	}
	if err == nil && n == 0 {
		return io.ErrNoProgress
	}
	if n == 0 && err != io.EOF { //nolint:errorlint // Only an exact EOF denotes a clean end of stream.
		return err
	}
	if e := r.Context().Err(); e != nil {
		return e
	}
	w.Header().Set("Content-Disposition", disposition)
	w.Header().Set("Content-Type", f.ContentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return nil
	}
	defer func() {
		if err != nil {
			err = &incompleteFile{cause: err}
		}
	}()
	if n > 0 {
		written, e := w.Write(buf[:n])
		if e != nil {
			return e
		}
		if written != n {
			return io.ErrShortWrite
		}
	}
	if err == io.EOF { //nolint:errorlint // Wrapped EOF is a failed read.
		return nil
	}
	if err != nil {
		return err
	}
	_, err = io.CopyBuffer(w, f.Body, buf)
	// Close triggered by cancellation can cause a blocked Read to return EOF.
	if err == nil && !stop() {
		return r.Context().Err()
	}
	return err
}
