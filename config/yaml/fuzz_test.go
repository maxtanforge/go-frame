package yaml_test

import (
	"strings"
	"testing"

	configyaml "github.com/maxtanforge/go-frame/config/yaml"
)

func FuzzScalarSource(f *testing.F) {
	for _, seed := range []string{"00123", "1e3", "0x1f", "1.10", "02100"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 256 || s == "" || strings.Trim(s, "0123456789") != "" {
			return
		}
		source, err := configyaml.Parse(strings.NewReader("id: " + s))
		if err == nil && source.Values["id"] != s {
			t.Fatal("changed decimal identifier")
		}
	})
}
