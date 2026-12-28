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

// GeneratedFile writes a download on demand without owning a reader.
type GeneratedFile struct {
	Name        string
	ContentType string
	// Write generates the download synchronously.
	// Headers are committed on the first nonempty write or successful return.
	// HEAD validates metadata but skips generation. Never retain the writer.
	Write func(context.Context, io.Writer) error `json:"-"`
}

// A transfer failure is distinct from a Close error after a complete body.
type incompleteFile struct{ cause error }

func (e *incompleteFile) Error() string { return e.cause.Error() }
func (e *incompleteFile) Unwrap() error { return e.cause }

// WriteFile consumes and closes f. HEAD validates metadata and closes without reading.
// Errors after commitment never append JSON.
func WriteFile(w http.ResponseWriter, r *http.Request, f File) error {
	return writeFile(w, r, f, nil)
}

// Send validates the download and executes the generator for non-HEAD requests.
func (f GeneratedFile) Send(w http.ResponseWriter, r *http.Request) error {
	return writeFile(w, r, File{Name: f.Name, ContentType: f.ContentType}, f.Write)
}

func writeFile(w http.ResponseWriter, r *http.Request, f File, generate func(context.Context, io.Writer) error) (err error) {
	defer func() { err = Failure(r.Context(), "stream", err) }()
	hasBody := !isnil.Check(f.Body)
	var stop func() bool
	if hasBody {
		closeBody := sync.OnceValue(f.Body.Close)
		stop = context.AfterFunc(r.Context(), func() {
			_ = closeBody() //nolint:errcheck // Deferred call retrieves the same cached close error.
		})
		defer func() {
			stop()
			if e := closeBody(); e != nil {
				err = errors.Join(err, e)
			}
		}()
	}
	if !hasBody && generate == nil {
		return errors.New("respond: provide exactly one file body or generator")
	}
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
	if err = requestContextError(r.Context()); err != nil {
		return err
	}
	commit := func() {
		w.Header().Set("Content-Disposition", disposition)
		w.Header().Set("Content-Type", f.ContentType)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
	}
	if r.Method == http.MethodHead {
		commit()
		return nil
	}
	if generate != nil {
		dst := &downloadWriter{ctx: r.Context(), out: w, commit: commit}
		err = generate(r.Context(), dst)
		if dst.err != nil && !errors.Is(err, dst.err) {
			err = errors.Join(err, dst.err)
		}
		if err == nil {
			err = requestContextError(r.Context())
		}
		if err != nil {
			if dst.started {
				return &incompleteFile{cause: err}
			}
			return err
		}
		if !dst.started {
			commit()
		}
		return nil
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
	if e := requestContextError(r.Context()); e != nil {
		return e
	}
	commit()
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
		return requestContextError(r.Context())
	}
	return err
}

// Keep the first transport error even when a third-party encoder ignores it.
type downloadWriter struct {
	ctx     context.Context
	out     io.Writer
	commit  func()
	started bool
	err     error
}

func (w *downloadWriter) Write(p []byte) (int, error) {
	if w.err == nil {
		w.err = requestContextError(w.ctx)
	}
	if w.err != nil || len(p) == 0 {
		return 0, w.err
	}
	if !w.started {
		w.commit()
		w.started = true
	}
	n, err := w.out.Write(p)
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	w.err = err
	return n, err
}
