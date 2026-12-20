package pagination

import (
	"errors"
	"math"
	"testing"
)

func TestBoundWindow(t *testing.T) {
	p := Policy{DefaultSize: 40, Limits: Limits{MaxSize: 2000, MaxOffset: 2000}}
	in, err := p.Bind(2, 2000)
	if err != nil {
		t.Fatal(err)
	}
	w, err := in.Window()
	if err != nil || w.Offset() != 2000 || w.FetchSize() != 2001 {
		t.Fatal(w, err)
	}
	in.Current++
	for _, bad := range []Input{in, {}, {Current: 1, Size: 20}} {
		if _, err := bad.Window(); !errors.Is(err, ErrInvalid) {
			t.Fatal("accepted unbound or changed fields")
		}
	}
	for _, bad := range []Policy{{}, {DefaultSize: 2, Limits: Limits{MaxSize: 1}}, {DefaultSize: 1, Limits: Limits{MaxSize: math.MaxInt64}}, {DefaultSize: 1, Limits: Limits{MaxSize: 2, MaxOffset: -1}}} {
		if bad.Validate() == nil {
			t.Fatalf("invalid policy %+v", bad)
		}
	}
}

func TestMapSlice(t *testing.T) {
	w, _ := NewWindow(2, 2, DefaultLimits())
	s, _ := NewSlice([]int{1, 2, 3}, w)
	convert := func(i int) (int, error) { return i * 2, nil }
	out, err := MapSlice(s, convert)
	if err != nil || !out.HasMore || out.Current != 2 || out.Size != 2 || len(out.Records) != 2 || out.Records[1] != 4 || s.Records[1] != 2 {
		t.Fatal(out, err)
	}
	empty, err := MapSlice(Slice[int]{}, convert)
	if err != nil || empty.Records == nil {
		t.Fatal(empty, err)
	}
	if _, err = MapSlice[int, int](s, nil); !errors.Is(err, ErrNilMapper) {
		t.Fatal(err)
	}
	sentinel := errors.New("conversion")
	failed, err := MapSlice(s, func(i int) (int, error) {
		if i == 2 {
			return 0, sentinel
		}
		return i, nil
	})
	if !errors.Is(err, sentinel) || failed.Records != nil {
		t.Fatal(failed, err)
	}
}
