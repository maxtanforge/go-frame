package request

import (
	"context"
	"fmt"
	"io"
	"maps"
	"math"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/maxtanforge/go-frame/internal/errdetail"
)

// FileLimits restricts one allowed file field. A zero Max uses the total limit.
type FileLimits struct {
	// MaxBytes applies to each individual file. Zero inherits MaxFileBytes.
	MaxBytes          int64    `json:"max_bytes,omitempty"`
	AllowedMediaTypes []string `json:"allowed_media_types,omitempty"`
	// AllowEmpty accepts named zero-byte files for this configured field.
	AllowEmpty bool `json:"allow_empty,omitempty"`
	Min        int  `json:"min,omitempty"`
	Max        int  `json:"max,omitempty"`
}

// MultipartOptions bounds the complete request and each streamed part. Files
// require explicit field names. AllowedMediaTypes checks declarations only;
// inspect file contents in the callback when a verified format is required.
type MultipartOptions struct {
	MaxBytes, MaxFileBytes, MaxFieldBytes int64
	MaxFiles, MaxFields, MaxParts         int
	FileFields, AllowedMediaTypes         []string
	FileLimits                            map[string]FileLimits
}

// Clone returns independent upload policies for registering handlers.
func (o MultipartOptions) Clone() MultipartOptions {
	o.FileFields = slices.Clone(o.FileFields)
	o.AllowedMediaTypes = slices.Clone(o.AllowedMediaTypes)
	o.FileLimits = maps.Clone(o.FileLimits)
	for key, limit := range o.FileLimits {
		limit.AllowedMediaTypes = slices.Clone(limit.AllowedMediaTypes)
		o.FileLimits[key] = limit
	}
	return o
}

// Upload is one streamed file handed to the callback.
// Reader is valid only during the synchronous callback. Filename is
// untrusted metadata, never a storage path. Do not retain Reader or use it in
// another goroutine. Store temporarily until the complete request is validated.
type Upload struct {
	Field, Filename, MediaType string
	Reader                     io.Reader
}

// UploadHandler stages one uploaded file; return an error to abort the stream.
type UploadHandler func(context.Context, Upload) error

func (o MultipartOptions) normalized() (MultipartOptions, error) {
	if o.MaxBytes < 0 || o.MaxFileBytes < 0 || o.MaxFieldBytes < 0 || o.MaxFiles < 0 || o.MaxFields < 0 || o.MaxParts < 0 || o.MaxFileBytes == math.MaxInt64 || o.MaxFieldBytes == math.MaxInt64 {
		return o, ErrSchema
	}
	if o.MaxBytes == 0 {
		o.MaxBytes = 8 << 20
	}
	if o.MaxFileBytes == 0 {
		o.MaxFileBytes = 4 << 20
	}
	if o.MaxFieldBytes == 0 {
		o.MaxFieldBytes = 4096
	}
	if o.MaxFiles == 0 {
		o.MaxFiles = 4
	}
	if o.MaxFields == 0 {
		o.MaxFields = 64
	}
	if o.MaxParts == 0 {
		o.MaxParts = 128
	}
	seen := map[string]bool{}
	for _, name := range o.FileFields {
		if !namePattern.MatchString(name) || seen[name] {
			return o, ErrSchema
		}
		seen[name] = true
	}
	remaining := min(o.MaxFiles, o.MaxParts)
	for name, count := range o.FileLimits {
		if !seen[name] || count.Min < 0 || count.Min > remaining || count.Max < 0 || count.Max > o.MaxFiles || (count.Max > 0 && count.Max < count.Min) {
			return o, ErrSchema
		}
		if count.MaxBytes < 0 || count.MaxBytes > o.MaxFileBytes || !validTypes(count.AllowedMediaTypes) {
			return o, ErrSchema
		}
		for _, media := range count.AllowedMediaTypes {
			if len(o.AllowedMediaTypes) > 0 && !slices.Contains(o.AllowedMediaTypes, media) {
				return o, ErrSchema
			}
		}
		remaining -= count.Min
	}
	if !validTypes(o.AllowedMediaTypes) {
		return o, ErrSchema
	}
	return o, nil
}

func validTypes(types []string) bool {
	for _, value := range types {
		media, params, e := mime.ParseMediaType(value)
		if e != nil || len(params) > 0 || media != value || strings.Contains(value, "*") || !strings.Contains(value, "/") {
			return false
		}
	}
	return true
}

// Validate checks options before accepting requests. Zero limits use defaults.
func (o MultipartOptions) Validate() error { _, e := o.normalized(); return e }

type uploadReader struct {
	ctx context.Context
	src io.Reader
	err error
}

func (r *uploadReader) Read(p []byte) (int, error) {
	if e := errdetail.ContextError(r.ctx); e != nil {
		r.err = e
		return 0, e
	}
	n, e := r.src.Read(p)
	if e != nil && e != io.EOF {
		r.err = e
	}
	return n, e
}

// StreamMultipart streams files to onFile and returns bounded form fields.
// It creates no temporary files. Callbacks may have run before a later request
// error: the caller owns staging, rollback and final commit. On error the unread
// request is not drained; net/http owns closing the incoming body.
func StreamMultipart(w http.ResponseWriter, r *http.Request, onFile UploadHandler, options ...MultipartOptions) (url.Values, error) {
	if len(options) > 1 {
		return nil, ErrSchema
	}
	o := MultipartOptions{}
	if len(options) == 1 {
		o = options[0]
	}
	o, err := o.normalized()
	if err != nil {
		return nil, err
	}
	ctx := r.Context()
	if err = errdetail.ContextError(ctx); err != nil {
		return nil, err
	}
	media, parameters, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "multipart/form-data" {
		return nil, inputFailure(415)
	}
	if r.Body == nil {
		return nil, inputFailure(400)
	}
	// Use a shallow request copy; never populate ParseForm/MultipartForm caches.
	copyRequest := *r
	copyRequest.Body = http.MaxBytesReader(w, r.Body, o.MaxBytes)
	// NextRawPart also returns bare EOF for a delimiter followed by a
	// truncated MIME header. Confirm the closing delimiter was observed.
	terminal := &boundaryReader{ReadCloser: copyRequest.Body, marker: "--" + parameters["boundary"] + "--"}
	copyRequest.Body = terminal
	m, err := copyRequest.MultipartReader()
	if err != nil {
		return nil, inputFailure(400)
	}
	counts := map[string]int{}
	for _, name := range o.FileFields {
		counts[name] = 0
	}
	types := map[string]bool{}
	for _, name := range o.AllowedMediaTypes {
		types[name] = true
	}
	values := url.Values{}
	parts, files, fields := 0, 0, 0
	for {
		if err = errdetail.ContextError(ctx); err != nil {
			return nil, err
		}
		// RawPart preserves the transmitted bytes: no implicit transfer decoding.
		part, e := m.NextRawPart()
		// Only the exact EOF signals the closing boundary. A wrapped EOF is a truncated stream.
		if e == io.EOF { //nolint:errorlint // Wrapped EOF is a truncated multipart body.
			if !terminal.complete && terminal.matched != len(terminal.marker) {
				return nil, inputFailure(400)
			}
			break
		}
		if e != nil {
			return nil, bodyFailure(e)
		}
		parts++
		if parts > o.MaxParts {
			return nil, inputFailure(413)
		}
		disposition, params, e := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
		name := params["name"]
		if e != nil || disposition != "form-data" || name == "" || len(name) > 512 || part.Header.Get("Content-Transfer-Encoding") != "" {
			return nil, inputFailure(400)
		}
		filename, isFile := params["filename"]
		if isFile && filename == "" {
			// Browsers send this placeholder when the picker has no selection.
			// Never count it, stage it, or silently discard a nonempty file.
			if _, ok := counts[name]; !ok {
				return nil, inputFailure(400)
			}
			n, err := io.Copy(io.Discard, io.LimitReader(part, 1))
			if err != nil {
				return nil, bodyFailure(err)
			}
			if n != 0 {
				return nil, inputFailure(400)
			}
		} else if !isFile {
			fields++
			if fields > o.MaxFields {
				return nil, inputFailure(413)
			}
			raw, e := io.ReadAll(io.LimitReader(&uploadReader{ctx: ctx, src: part}, o.MaxFieldBytes+1))
			if e != nil {
				return nil, bodyFailure(e)
			}
			if int64(len(raw)) > o.MaxFieldBytes {
				return nil, inputFailure(413)
			}
			if !utf8.Valid(raw) {
				return nil, inputFailure(400)
			}
			values.Add(name, string(raw))
		} else {
			files++
			if files > o.MaxFiles {
				return nil, inputFailure(413)
			}
			if _, ok := counts[name]; !ok || onFile == nil {
				return nil, inputFailure(400)
			}
			counts[name]++
			if limit := o.FileLimits[name].Max; limit > 0 && counts[name] > limit {
				return nil, inputFailure(413)
			}
			contentType := part.Header.Get("Content-Type")
			if contentType == "" {
				contentType = "application/octet-stream"
			}
			media, _, e := mime.ParseMediaType(contentType)
			if e != nil {
				return nil, inputFailure(400)
			}
			limit, configured := o.FileLimits[name]
			if len(types) > 0 && !types[media] || len(limit.AllowedMediaTypes) > 0 && !slices.Contains(limit.AllowedMediaTypes, media) {
				return nil, inputFailure(415)
			}
			// NextRawPart can block until the request budget has elapsed.
			if err = errdetail.ContextError(ctx); err != nil {
				return nil, err
			}
			stream := &uploadReader{ctx: ctx, src: part}
			maxBytes := o.MaxFileBytes
			if limit.MaxBytes > 0 {
				maxBytes = limit.MaxBytes
			}
			limited := &io.LimitedReader{R: stream, N: maxBytes + 1}
			e = onFile(ctx, Upload{Field: name, Filename: part.FileName(), MediaType: media, Reader: limited})
			if stream.err != nil {
				return nil, bodyFailure(stream.err)
			}
			if limited.N == 0 {
				return nil, inputFailure(413)
			}
			if err = errdetail.ContextError(ctx); err != nil {
				return nil, err
			}
			if e != nil {
				return nil, fmt.Errorf("multipart upload: %w", e)
			}
			// A callback may inspect only a prefix; still enforce the full part limit.
			_, e = io.Copy(io.Discard, limited)
			if e != nil {
				return nil, bodyFailure(e)
			}
			if limited.N == 0 {
				return nil, inputFailure(413)
			}
			if configured && !limit.AllowEmpty && limited.N == maxBytes+1 {
				return nil, inputFailure(400)
			}
		}
		if e = part.Close(); e != nil {
			return nil, bodyFailure(e)
		}
	}
	// The epilogue is part of the total body limit even after the final boundary.
	if _, err = io.Copy(io.Discard, copyRequest.Body); err != nil {
		return nil, bodyFailure(err)
	}
	if err = errdetail.ContextError(ctx); err != nil {
		return nil, err
	}
	for name, limit := range o.FileLimits {
		if counts[name] < limit.Min {
			return nil, inputFailure(400)
		}
	}
	return values, nil
}

// boundaryReader recognizes a closing delimiter across arbitrary read splits.
// It retains only the matched length, never the uploaded body.
type boundaryReader struct {
	io.ReadCloser
	marker   string
	matched  int
	complete bool
}

func (b *boundaryReader) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if !b.complete {
		for _, c := range p[:n] {
			if c == '\n' {
				if b.matched == len(b.marker) {
					b.complete = true
					break
				}
				b.matched = 0
			} else if b.matched >= 0 && b.matched < len(b.marker) && c == b.marker[b.matched] {
				b.matched++
			} else if b.matched != len(b.marker) || c != '\r' && c != ' ' && c != '\t' {
				b.matched = -1
			}
		}
	}
	return n, err
}
