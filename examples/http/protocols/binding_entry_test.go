package protocols

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFormDecodesAndValidatesURLEncodedInput(t *testing.T) {
	calls := 0
	var got QueryInput
	h, err := NewQueryHandler(func(_ context.Context, in QueryInput) (QueryResult, error) {
		calls++
		got = in
		return QueryResult{Keyword: in.Keyword, Limit: in.Limit, Matches: []string{}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	post := func(form string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/search", strings.NewReader(form))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := post("keyword=frame&limit=5"); w.Code != 200 || got != (QueryInput{Keyword: "frame", Limit: 5}) {
		t.Fatalf("valid form: %d %+v %s", w.Code, got, w.Body.String())
	}
	if w := post("keyword=frame"); w.Code != 200 || got.Limit != 20 {
		t.Fatalf("default applies to an absent field: %d %+v", w.Code, got)
	}
	for form, want := range map[string]int{"keyword=frame&limit=500": 400, "limit=5": 400} {
		if w := post(form); w.Code != want {
			t.Fatalf("%q: got %d, want %d: %s", form, w.Code, want, w.Body.String())
		}
	}
	if calls != 2 {
		t.Fatalf("callback ran %d times; validation failures must not reach it", calls)
	}
}

func TestXMLEchoAnswersWithXML(t *testing.T) {
	h, err := NewXMLEcho(func(_ context.Context, m Message) (Reply, error) { return Reply{Content: "echo: " + m.Content}, nil })
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "/", strings.NewReader(`<xml><MsgType>text</MsgType><Content>hello</Content></xml>`))
	r.Header.Set("Content-Type", "application/xml")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "application/xml") {
		t.Fatalf("%d %s", w.Code, w.Header())
	}
	var reply Reply
	if err := json.Unmarshal(w.Body.Bytes(), &reply); err == nil {
		t.Fatal("XML reply must not be a JSON envelope")
	}
	if body := w.Body.String(); !strings.Contains(body, "<Reply>") || !strings.Contains(body, "<Content>echo: hello</Content>") {
		t.Fatalf("unexpected XML: %s", body)
	}
	// An invalid message is rejected before the callback, with a JSON error.
	r = httptest.NewRequest("POST", "/", strings.NewReader(`<xml><Content>hello</Content></xml>`))
	r.Header.Set("Content-Type", "application/xml")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 400 {
		t.Fatalf("missing MsgType: got %d, want 400", w.Code)
	}
}

func TestInterceptorsRefuseReadOnlyWork(t *testing.T) {
	readOnly := false
	var accepted EventResult
	event, err := NewEventHandler(func() bool { return readOnly }, func(_ context.Context, path EventPath, input EventInput) (EventResult, error) {
		accepted = EventResult{Accepted: true, ID: path.ID, Action: input.Action}
		return accepted, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	note, err := NewNoteHandler(func() bool { return readOnly }, func(_ context.Context, in NoteInput) (NoteResult, error) {
		return NoteResult{Length: len(in.Text), Stored: true}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	post := func(h http.Handler, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if pathValue := r.PathValue("id"); pathValue == "" {
			r.SetPathValue("id", "evt-1")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	if w := post(event, "/events/evt-1", `{"action":"ack"}`); w.Code != 200 || accepted != (EventResult{Accepted: true, ID: "evt-1", Action: "ack"}) {
		t.Fatalf("pair interceptor must pass through: %d %+v %s", w.Code, accepted, w.Body.String())
	}
	var envelope struct {
		Data NoteResult `json:"data"`
	}
	w := post(note, "/notes", `{"text":"hello"}`)
	if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil || w.Code != 200 || envelope.Data != (NoteResult{Length: 5, Stored: true}) {
		t.Fatalf("single interceptor must pass through: %d %s", w.Code, w.Body.String())
	}

	readOnly = true
	for name, tc := range map[string]struct {
		handler http.Handler
		body    string
	}{
		"event": {event, `{"action":"ack"}`},
		"note":  {note, `{"text":"hello"}`},
	} {
		if w := post(tc.handler, "/events/evt-1", tc.body); w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "service is read-only") {
			t.Fatalf("%s: read-only work must answer 503, got %d %s", name, w.Code, w.Body.String())
		}
	}

	readOnly = false
	if w := post(event, "/events/evt-1", `{"action":"explode"}`); w.Code != 400 {
		t.Fatalf("invalid action must answer 400 before any interceptor, got %d", w.Code)
	}
}
