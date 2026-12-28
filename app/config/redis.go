package config

import (
	"errors"
	"math"
	"time"

	"github.com/maxtanforge/go-frame/config"
	"github.com/maxtanforge/go-frame/internal/redisaddr"
)

// Validate checks Redis settings without opening files or network connections.
func (c RedisConfig) Validate() error {
	if c.Addr != "" {
		if err := redisaddr.Validate(c.Addr); err != nil {
			if errors.Is(err, redisaddr.ErrPort) {
				return config.Invalid("addr", config.RuleRange)
			}
			return config.Invalid("addr", config.RuleFormat)
		}
	}
	if c.DB < 0 || c.DB > math.MaxInt32 {
		return config.Invalid("db", config.RuleRange)
	}
	if c.PoolSize <= 0 || int64(c.PoolSize) > math.MaxInt32 {
		return config.Invalid("pool_size", config.RuleRange)
	}
	if c.MaxRetries < 0 {
		return config.Invalid("max_retries", config.RuleRange)
	}
	for _, v := range []struct {
		path  string
		value time.Duration
	}{
		{"dial_timeout", c.DialTimeout}, {"read_timeout", c.ReadTimeout}, {"write_timeout", c.WriteTimeout}, {"pool_timeout", c.PoolTimeout},
	} {
		if v.value <= 0 {
			return config.Invalid(v.path, config.RuleRange)
		}
	}
	if !c.TLSEnabled && (c.TLSCAFile != "" || c.TLSCertFile != "" || c.TLSKeyFile != "" || c.TLSServerName != "") {
		return config.Invalid("tls_enabled", config.RuleRelation)
	}
	if (c.TLSCertFile == "") != (c.TLSKeyFile == "") {
		path := "tls_key_file"
		if c.TLSCertFile == "" {
			path = "tls_cert_file"
		}
		return config.Invalid(path, config.RuleRelation)
	}
	return nil
}
