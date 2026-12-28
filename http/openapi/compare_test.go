package openapi_test

import (
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/http/openapi"
	"github.com/stretchr/testify/require"
)

func TestCompare(t *testing.T) {
	const previous = `{"info":{"version":"v1"},"paths":{"/lost":{"delete":{}},"/items":{"post":{
   "x-access":"authenticated",
   "parameters":[{"name":"tag","in":"query","schema":{"enum":[9007199254740992,9007199254740993]}}],
   "requestBody":{"content":{"application/json":{"schema":{"type":"object","properties":{"note":{"anyOf":[{"type":"string"},{"type":"null"}]}}}}}},
   "responses":{"200":{"content":{"application/json":{"schema":{"type":"object","properties":{
      "data":{"type":"array","items":{"type":"object","properties":{"amount":{"type":"number"},"private":{"type":"string"}}}},
      "meta":{"type":"object","properties":{"id":{"type":"integer"}}}
   }}}}}}
 }}}}`
	current := strings.NewReplacer(`"/lost":{"delete":{}},`, "", "authenticated", "public",
		"9007199254740992,", "", `"type":"object","properties":{"note":{"anyOf":[{"type":"string"},{"type":"null"}]}`, `"type":"object","required":["note"],"properties":{"note":{"type":"string"}`,
		`,"private":{"type":"string"}`, "", `"number"`, `"integer"`, `"meta":{"type":"object","properties":{"id":{"type":"integer"}}}`, `"meta":{"anyOf":[{"type":"object","additionalProperties":{}},{"type":"null"}]}`).Replace(previous)
	changes, err := openapi.Compare([]byte(previous), []byte(current))
	require.NoError(t, err)
	require.Equal(t, []openapi.Change{
		{Kind: openapi.OperationRemoved, Operation: "DELETE /lost"},
		{Kind: openapi.AccessChanged, Operation: "POST /items"},
		{Kind: openapi.InputRequired, Operation: "POST /items", Field: "body.note"},
		{Kind: openapi.NullRejected, Operation: "POST /items", Field: "body.note"},
		{Kind: openapi.EnumNarrowed, Operation: "POST /items", Field: "query.tag"},
		{Kind: openapi.TypeChanged, Operation: "POST /items", Field: "response.200.data[].amount"},
		{Kind: openapi.ResponseFieldRemoved, Operation: "POST /items", Field: "response.200.data[].private"},
		{Kind: openapi.ResponseOpened, Operation: "POST /items", Field: "response.200.meta"},
	}, changes)
	same, err := openapi.Compare([]byte(previous), []byte(strings.Replace(previous, "v1", "v2", 1)))
	require.NoError(t, err)
	require.Empty(t, same)
	for _, invalid := range []string{`{"info":{"version":"a","version":"b"}}`, `{"info":{"version":null}}`, previous + previous} {
		_, err := openapi.Compare([]byte(previous), []byte(invalid))
		require.Error(t, err)
	}
}
