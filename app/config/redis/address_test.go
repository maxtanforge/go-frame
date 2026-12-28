package redis_test

import (
	"testing"

	appconfig "github.com/maxtanforge/go-frame/app/config"
	adapter "github.com/maxtanforge/go-frame/app/config/redis"
	"github.com/maxtanforge/go-frame/config"
	"github.com/maxtanforge/go-frame/redis"
	"github.com/stretchr/testify/require"
)

// Both the configuration preflight and a direct pool construction must reject
// malformed endpoints, before a TLS file read, DNS lookup or connection attempt.
func TestRedisAddressContract(t *testing.T) {
	for _, tc := range []struct {
		addr string
		rule config.Rule
	}{
		{"cache:+6379", config.RuleFormat},
		{"cache secret:6379", config.RuleFormat},
		{"secret@host:6379", config.RuleFormat},
		{"secret/path:6379", config.RuleFormat},
		{"cache\x00secret:6379", config.RuleFormat},
		{"[not:ipv6]:6379", config.RuleFormat},
		{"cache:65536", config.RuleRange},
		{"cache:0", config.RuleRange},
	} {
		t.Run(tc.addr, func(t *testing.T) {
			c := appconfig.Defaults().Redis
			_, err := config.Decode(c, config.Source{Name: "file", Values: map[string]string{"addr": tc.addr}})
			var field *config.FieldError
			require.ErrorAs(t, err, &field)
			require.Equal(t, "addr", field.Path)
			require.Equal(t, tc.rule, field.Rule)
			require.NotContains(t, err.Error(), "secret")

			c.Addr, c.TLSEnabled, c.TLSCAFile = tc.addr, true, "secret.pem"
			_, err = adapter.Options(c)
			require.Error(t, err)
			require.NotContains(t, err.Error(), "REDIS_TLS_CA_FILE")

			pool, err := redis.Open(redis.Options{Addr: tc.addr})
			if pool != nil {
				require.NoError(t, pool.Close())
			}
			require.Error(t, err)
			require.Nil(t, pool)
			require.NotContains(t, err.Error(), "secret")
		})
	}
	for _, addr := range []string{"localhost:1", "127.0.0.1:6379", "[::1]:65535", "[fe80::1%eth0]:6379"} {
		t.Run(addr, func(t *testing.T) {
			c := appconfig.Defaults().Redis
			c.Addr = addr
			opts, err := adapter.Options(c)
			require.NoError(t, err)
			pool, err := redis.Open(opts)
			require.NoError(t, err)
			require.NoError(t, pool.Close())
		})
	}
}
