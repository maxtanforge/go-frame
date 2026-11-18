package config

import (
	"testing"

	"github.com/maxtanforge/go-frame/config"
	"github.com/stretchr/testify/require"
)

func TestDatabaseDriverSelection(t *testing.T) {
	for _, tc := range []struct{ value, want string }{{"mysql", "mysql"}, {"postgres", "postgres"}} {
		c, err := LoadFrom(lookup(map[string]string{"DATABASE_DRIVER": tc.value}))
		require.NoError(t, err)
		require.Equal(t, tc.want, c.Database.Driver)
		require.Empty(t, c.Database.URL)
	}
	for _, value := range []string{"", " ", "\t"} {
		_, err := LoadFrom(lookup(map[string]string{"DATABASE_DRIVER": value}))
		assertBuiltinDiagnostic(t, err, "database.driver", "DATABASE_DRIVER", "environment", config.RuleRequired)
		c := Defaults()
		c.Database.Driver = value
		require.Error(t, c.Validate())
		_, err = config.Decode(c)
		assertBuiltinDiagnostic(t, err, "database.driver", "DATABASE_DRIVER", "defaults", config.RuleRequired)
	}
	c := Defaults()
	c.Database.Driver = ""
	require.Error(t, c.Validate())
}

func TestDatabaseIdleDefaultFollowsOverriddenOpenLimit(t *testing.T) {
	c, err := LoadFrom(lookup(map[string]string{"DB_MAX_OPEN_CONNS": "2"}))
	require.NoError(t, err)
	require.Equal(t, 2, c.Database.MaxIdleConns)

	_, err = LoadFrom(lookup(map[string]string{"DB_MAX_OPEN_CONNS": "2", "DB_MAX_IDLE_CONNS": "3"}))
	assertBuiltinDiagnostic(t, err, "database.max_idle_conns", "DB_MAX_IDLE_CONNS", "environment", config.RuleRelation)
	_, err = LoadFrom(lookup(map[string]string{"DB_MAX_OPEN_CONNS": "2", "DB_MAX_IDLE_CONNS": "0"}))
	assertBuiltinDiagnostic(t, err, "database.max_idle_conns", "DB_MAX_IDLE_CONNS", "environment", config.RuleRange)
}

func TestDatabaseIdleDefaultInComposedConfig(t *testing.T) {
	type settings struct {
		Database DatabaseConfig `config:"sql"`
	}
	p, err := config.Prepare(settings{Database: Defaults().Database})
	require.NoError(t, err)
	open := config.Source{Name: "file", Values: map[string]string{"sql.max_open_conns": "2"}}
	result, err := p.Decode(open)
	require.NoError(t, err)
	require.Equal(t, 2, result.Value.Database.MaxIdleConns)
	require.Contains(t, result.Entries, config.Entry{Path: "sql.max_idle_conns", Env: "DB_MAX_IDLE_CONNS", Source: "defaults", Value: "2"})
	explicit := config.Source{Name: "defaults", Values: map[string]string{"sql.max_idle_conns": "5"}}
	result, err = p.Decode(explicit, open)
	require.NoError(t, err)
	require.Equal(t, 5, result.Value.Database.MaxIdleConns)
	require.Error(t, result.Value.Database.Validate())
	result, err = p.Decode()
	require.NoError(t, err)
	require.Equal(t, 5, result.Value.Database.MaxIdleConns)
}
