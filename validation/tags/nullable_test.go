package tags_test

import (
	"reflect"
	"testing"

	"github.com/maxtanforge/go-frame/optional"
	"github.com/maxtanforge/go-frame/validation"
	"github.com/maxtanforge/go-frame/validation/tags"
	"github.com/stretchr/testify/require"
)

type nullInput struct {
	Note optional.Field[string] `v:"present"`
}

// A null on a field without nullable is rejected exactly once, and the message
// follows Messages and Language like every other rule instead of fixed text.
func TestPreparedNullRejectionFollowsLanguageAndMessages(t *testing.T) {
	typ := reflect.TypeFor[nullInput]()
	value := &nullInput{Note: optional.Field[string]{Present: true, Null: true}}
	states := map[string]validation.FieldState{"Note": {Path: validation.Path{"note"}, Label: "Note", Present: true, Null: true}}
	for name, tc := range map[string]struct {
		options tags.Options
		want    string
	}{
		"zh":     {tags.Options{}, "Note不能为 null"},
		"en":     {tags.Options{Language: "en"}, "Note must not be null"},
		"custom": {tags.Options{Messages: map[string]string{"Note.nullable": "pick one"}}, "pick one"},
	} {
		t.Run(name, func(t *testing.T) {
			p, err := tags.Prepare(typ, tc.options)
			require.NoError(t, err)
			var all *validation.Errors
			require.ErrorAs(t, p.Validate(value, states), &all)
			require.Equal(t, []validation.Issue{{Path: validation.Path{"note"}, Code: "required", Message: tc.want}}, all.Issues())
		})
	}
}
