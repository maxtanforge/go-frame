package dotenv_test

import (
	"bytes"
	"testing"

	"github.com/maxtanforge/go-frame/config/dotenv"
)

// Editors on Windows save "UTF-8 with BOM"; the YAML source accepts it, so the
// dotenv source must not report a misleading syntax error on the first key.
func TestParsesLeadingUTF8BOM(t *testing.T) {
	// 0xEF 0xBB 0xBF is the UTF-8 encoding of U+FEFF.
	document := append([]byte{0xEF, 0xBB, 0xBF}, "FRAME_DOTENV_TEST=value\nNEXT=2\n"...)
	source, err := dotenv.Parse(bytes.NewReader(document))
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"FRAME_DOTENV_TEST": "value", "NEXT": "2"} {
		if got, ok := source.Lookup(key); !ok || got != want {
			t.Errorf("%s = %q, %v", key, got, ok)
		}
	}
}
