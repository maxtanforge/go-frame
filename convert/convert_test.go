package convert_test

import (
	"errors"
	"sync"
	"testing"

	"github.com/maxtanforge/go-frame/convert"
	"github.com/stretchr/testify/require"
)

type Identity struct {
	ID string
}

type record struct {
	*Identity
	PrevName string
	Card     string
	Photo    *string
	Active   bool
	Labels   []string
	Key      string `convert:"-"`
}

type summary struct {
	Identity
	Name   string `convert:"PrevName"`
	Active bool
	Labels []string
	Card   string  `convert:"-"`
	Photo  *string `convert:"-"`
}

func TestToSelectsPublicFields(t *testing.T) {
	in := record{Identity: &Identity{"1"}, PrevName: "Ada", Card: "full", Photo: new("private"), Labels: []string{"one"}}
	got, err := convert.To[summary](&in)
	require.NoError(t, err)
	require.Equal(t, summary{Identity: Identity{"1"}, Name: "Ada", Labels: []string{"one"}}, got)
	require.Same(t, &in.Labels[0], &got.Labels[0])

	// The plan owns no data, including values read through embedded pointers.
	in.ID = "2"
	in.Active = true
	next, err := convert.To[summary](in)
	require.NoError(t, err)
	require.Equal(t, "2", next.ID)
	require.True(t, next.Active)
	require.Equal(t, "1", got.ID)
}

func TestPrepareReusableEmbeddedDestination(t *testing.T) {
	type Audit struct {
		*Identity
		Photo *string
	}
	type view struct{ *Audit }
	project, err := convert.Prepare[view, *record]()
	require.NoError(t, err)
	in := &record{Identity: &Identity{"1"}}
	first, err := project(in)
	require.NoError(t, err)
	require.Nil(t, first.Photo)
	require.Equal(t, "1", first.ID)
	in.Photo = new("photo")
	second, err := project(in)
	require.NoError(t, err)
	require.NotSame(t, in.Identity, second.Identity)
	require.NotSame(t, first.Audit, second.Audit)
	require.Same(t, in.Photo, second.Photo)
	_, err = project(nil)
	require.ErrorIs(t, err, convert.ErrNilSource)
}

func TestSliceAllOrNothing(t *testing.T) {
	rows := []*record{{Identity: &Identity{"a"}}, {Identity: &Identity{"b"}}}
	got, err := convert.Slice[summary](rows)
	require.NoError(t, err)
	require.Equal(t, []summary{{Identity: Identity{"a"}}, {Identity: Identity{"b"}}}, got)
	rows[1] = nil
	got, err = convert.Slice[summary](rows)
	require.ErrorIs(t, err, convert.ErrNilSource)
	require.ErrorContains(t, err, "[1]")
	require.Nil(t, got)
	got, err = convert.Slice[summary]([]record(nil))
	require.NoError(t, err)
	require.NotNil(t, got)
	require.Empty(t, got)
	_, err = convert.Slice[summary]([]Identity{})
	require.ErrorIs(t, err, convert.ErrSchema)
}

func TestNilEmbeddedSourceDoesNotLeakPartialValues(t *testing.T) {
	type view struct {
		Active bool
		ID     string
	}
	v, err := convert.To[view](record{Active: true})
	require.ErrorIs(t, err, convert.ErrNilSource)
	require.ErrorContains(t, err, "ID")
	require.Zero(t, v)
	// Unselected fields do not require a non-nil embedded pointer.
	_, err = convert.To[struct{ Active bool }](record{Active: true})
	require.NoError(t, err)
}

type left struct{ ID string }

func (left) Name() string { panic("must not call source methods") }

func invalid[D, S any](t *testing.T, src S) {
	t.Helper()
	_, err := convert.Prepare[D, S]()
	require.ErrorIs(t, err, convert.ErrSchema)
	out, err := convert.To[D](src)
	require.ErrorIs(t, err, convert.ErrSchema)
	require.Zero(t, out)
	require.NotContains(t, err.Error(), "private-value")
}

func TestStrictFields(t *testing.T) {
	type code string
	in := left{ID: "private-value"}
	invalid[struct{ ID code }](t, in)
	invalid[struct{ ID *string }](t, in)
	invalid[struct{ Name string }](t, in)
	invalid[struct {
		Username string `json:"UserName" db:"UserName" orm:"UserName"`
	}](t, struct{ UserName string }{})
	invalid[struct{ ID string }](t, struct {
		Other string `json:"ID" db:"ID"`
	}{})
	invalid[struct{ Key string }](t, record{})
	invalid[struct {
		ID string `convert:""`
	}](t, in)
	invalid[struct {
		ID string `convert:"ID,optional"`
	}](t, in)
	invalid[struct {
		ID string `convert:"Identity.ID"`
	}](t, record{})
	invalid[struct {
		Identity `convert:"Other"`
	}](t, in)
	invalid[Identity](t, 42)
	invalid[Identity](t, new(*record))
	invalid[Identity, any](t, in)
	invalid[*Identity](t, in)
	invalid[string](t, in)
	invalid[struct{ private string }](t, in)
}

func TestEmbeddingConflictsAndRecursion(t *testing.T) {
	type Other struct{ ID string }
	type Both struct {
		Identity
		Other
	}
	type Shadow struct {
		Identity
		ID string
	}
	type Loop struct {
		*Loop
		ID string
	}
	invalid[Identity](t, Both{})
	invalid[Both](t, Identity{})
	invalid[Identity](t, Shadow{})
	invalid[Shadow](t, Identity{})
	invalid[Identity](t, Loop{})
	invalid[Loop](t, Identity{})
}

func TestSkipEmbeddedGroup(t *testing.T) {
	type Contact struct{ Email string }
	type member struct {
		Identity
		*Contact
	}
	type view struct {
		Identity
		*Contact `convert:"-"`
	}
	in := member{Identity{"1"}, &Contact{"private-address"}}
	got, err := convert.To[view](in)
	require.NoError(t, err)
	require.Equal(t, "1", got.ID)
	require.Nil(t, got.Contact)
	invalid[Contact](t, got)
}

func TestConcurrentUse(t *testing.T) {
	type src struct{ N int }
	type dest struct{ N int }
	var wg sync.WaitGroup
	for i := range 32 {
		wg.Go(func() {
			got, err := convert.To[dest](src{i})
			if err != nil || got.N != i {
				t.Errorf("got %v, %v", got, err)
			}
			_, err = convert.To[Identity](src{i})
			if !errors.Is(err, convert.ErrSchema) {
				t.Errorf("invalid mapping: %v", err)
			}
		})
	}
	wg.Wait()
}

func TestOpaqueDestinationEmbeddingRequiresExplicitChoice(t *testing.T) {
	type Amount struct{ cents int64 }
	type Record struct {
		ID string
		Amount
	}
	in := Record{"1", Amount{42}}
	invalid[Record](t, in)
	invalid[struct {
		ID string
		*Amount
	}](t, in)
	type Marker struct{}
	type view struct {
		Marker
		ID     string
		Amount `convert:"-"`
	}
	got, err := convert.To[view](in)
	require.NoError(t, err)
	require.Equal(t, view{ID: "1"}, got)
	type named struct {
		ID    string
		Value Amount
	}
	out, err := convert.To[named](named{"1", in.Amount})
	require.NoError(t, err)
	require.Equal(t, in.Amount, out.Value)
}
