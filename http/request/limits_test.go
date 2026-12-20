package request

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/validation"
	"github.com/stretchr/testify/require"
)

func TestTotalJSONBudget(t *testing.T) {
	data := "[" + strings.Repeat("["+strings.Repeat("0,", 999)+"0],", 20) + "0]"
	_, err := readPreparedJSON(json.NewDecoder(strings.NewReader(data)), 0, Options{MaxItems: 1000, MaxFields: 64, MaxDepth: 16})
	require.Error(t, err)
}
func TestTimeRangeAndOrder(t *testing.T) {
	v := reflect.New(preparedTime).Elem()
	require.False(t, setText(v, "9223372036854775807"))
	s := &Schema{fields: []Field{{Path: validation.Path{"name"}}}}
	out := s.OrderIssues([]validation.Issue{{Code: "validation"}, {Path: validation.Path{"name"}, Code: "required"}})
	require.Equal(t, "required", out[0].Code)
}
func FuzzPreparedJSON(f *testing.F) {
	for _, s := range []string{`{"id":1}`, `{"a":[null]}`, `{"x":1,"x":2}`, "["} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 8192 {
			t.Skip()
		}
		_, _ = readPreparedJSON(json.NewDecoder(strings.NewReader(s)), 0, Options{MaxDepth: 8, MaxFields: 16, MaxItems: 16})
	})
}
