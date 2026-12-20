package config

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestListEscaping(t *testing.T) {
	value := []string{"a\x01b", "\a\v\n\"<name>", "\\", "中文"}
	encoded := formatValue(reflect.ValueOf(value), false)
	var out []string
	require.NoError(t, json.Unmarshal([]byte(encoded), &out))
	require.Equal(t, value, out)
}
func BenchmarkListEncoding(b *testing.B) {
	for _, n := range []int{1024, 2048} {
		v := reflect.ValueOf(make([]int, n))
		b.Run(expectedType(v.Type())+string(rune('0'+n/1024))+"K", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				formatValue(v, false)
			}
		})
	}
}
