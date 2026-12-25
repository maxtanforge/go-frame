package protocols

import (
	"context"
	"errors"
	"net/http"

	"github.com/maxtanforge/go-frame/http/binding"
	"github.com/maxtanforge/go-frame/http/httperror"
)

// ErrReadOnly marks work refused while the service runs in read-only mode.
var ErrReadOnly = errors.New("service is read-only")

// EventPath and EventInput come from different sources: a route parameter and
// the JSON body. EventResult is the response view.
type EventPath struct {
	ID string `path:"id" v:"required" label:"事件 ID"`
}

// EventInput carries the requested action.
type EventInput struct {
	Action string `json:"action" v:"required,oneof=ack retry drop" label:"动作"`
}

// EventResult is the response view of one accepted event.
type EventResult struct {
	Accepted bool   `json:"accepted"`
	ID       string `json:"id"`
	Action   string `json:"action"`
}

// NoteInput and NoteResult are a single-source JSON command.
type NoteInput struct {
	Text string `json:"text" v:"required,max=200" label:"备注"`
}

// NoteResult reports the stored note.
type NoteResult struct {
	Length int  `json:"length"`
	Stored bool `json:"stored"`
}

// readOnlyGate and readOnlyPair wrap typed callbacks and refuse work while the
// service is read-only. Interceptors run after decoding and validation, so they
// only ever see typed, valid input, and unwind in reverse declaration order.
func readOnlyGate[Req, Res any](readOnly func() bool) binding.Interceptor[Req, Res] {
	return func(next binding.Handler[Req, Res]) binding.Handler[Req, Res] {
		return func(ctx context.Context, input *Req) (*Res, error) {
			if readOnly() {
				return nil, ErrReadOnly
			}
			return next(ctx, input)
		}
	}
}

func readOnlyPair[Path, Input, Res any](readOnly func() bool) binding.PairInterceptor[Path, Input, Res] {
	return func(next binding.PairHandler[Path, Input, Res]) binding.PairHandler[Path, Input, Res] {
		return func(ctx context.Context, path *Path, input *Input) (*Res, error) {
			if readOnly() {
				return nil, ErrReadOnly
			}
			return next(ctx, path, input)
		}
	}
}

// publicError maps the example's own sentinel to a public HTTP error. Every
// other error keeps the binding default: validation answers 400, and unknown
// errors stay private and answer 500.
func publicError(err error) error {
	if errors.Is(err, ErrReadOnly) {
		return &httperror.Error{Status: http.StatusServiceUnavailable, Message: "service is read-only", Err: err}
	}
	return err
}

// NewEventHandler binds path and body separately, then applies one pair
// interceptor before the JSON-with-path entry compiles the callback.
func NewEventHandler(readOnly func() bool, accept func(context.Context, EventPath, EventInput) (EventResult, error)) (http.Handler, error) {
	if readOnly == nil || accept == nil {
		return nil, errors.New("event requires a read-only flag and an accept callback")
	}
	acceptPair := binding.PairHandler[EventPath, EventInput, EventResult](func(ctx context.Context, path *EventPath, input *EventInput) (*EventResult, error) {
		result, err := accept(ctx, *path, *input)
		if err != nil {
			return nil, err
		}
		return &result, nil
	})
	handler, err := binding.InterceptPair(acceptPair, readOnlyPair[EventPath, EventInput, EventResult](readOnly))
	if err != nil {
		return nil, err
	}
	return binding.JSONWithPath(handler, binding.Options{MapError: publicError, PathParams: func(r *http.Request) map[string]string {
		return map[string]string{"id": r.PathValue("id")}
	}})
}

// NewNoteHandler applies a single-source interceptor to a JSON command.
func NewNoteHandler(readOnly func() bool, store func(context.Context, NoteInput) (NoteResult, error)) (http.Handler, error) {
	if readOnly == nil || store == nil {
		return nil, errors.New("note requires a read-only flag and a store callback")
	}
	storeNote := binding.Handler[NoteInput, NoteResult](func(ctx context.Context, input *NoteInput) (*NoteResult, error) {
		result, err := store(ctx, *input)
		if err != nil {
			return nil, err
		}
		return &result, nil
	})
	handler, err := binding.Intercept(storeNote, readOnlyGate[NoteInput, NoteResult](readOnly))
	if err != nil {
		return nil, err
	}
	return binding.JSON(handler, binding.Options{MapError: publicError})
}
