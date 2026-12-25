package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIntegrationEvidence(t *testing.T) {
	const mysql = `{"Package":"github.com/maxtanforge/go-frame/database/mysql","Action":"pass","Test":"TestIntegration"}`
	const postgres = `{"Package":"github.com/maxtanforge/go-frame/database/postgres","Action":"pass","Test":"TestIntegration"}`
	const child = `{"Package":"github.com/maxtanforge/go-frame/examples/database/ent","Action":"pass","Test":"TestIntegrationEnt/mysql"}`
	checks := []string{"database/mysql:TestIntegration", "database/postgres:TestIntegration", "examples/database/ent:TestIntegrationEnt/mysql"}
	complete := mysql + postgres + child
	require.NoError(t, verify(strings.NewReader(complete), checks))
	for name, input := range map[string]string{
		"same test in another package": mysql + mysql + child,
		"wrong engine":                 mysql + postgres + strings.Replace(child, "/mysql", "/postgres", 1),
		"output only":                  mysql + strings.Replace(postgres, "pass", "output", 1) + child,
		"skipped subtest":              complete + `{"Action":"skip","Test":"TestOther/secret"}`,
		"failed package":               complete + `{"Action":"fail","Output":"secret"}`,
		"truncated":                    complete + `{"secret":`,
		"empty":                        "",
	} {
		t.Run(name, func(t *testing.T) {
			err := verify(strings.NewReader(input), checks)
			require.Error(t, err)
			require.NotContains(t, err.Error(), "secret")
		})
	}
}
