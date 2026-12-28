// Package redisaddr validates Redis TCP endpoints before driver or TLS setup.
package redisaddr

import (
	"errors"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	ErrFormat = errors.New("redis: expected a host and decimal port")
	ErrPort   = errors.New("redis: port must be between 1 and 65535")
)

// Validate checks syntax without DNS lookups or echoing the supplied address.
func Validate(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || host == "" || port == "" || !utf8.ValidString(host) || strings.ContainsAny(host, "/\\@?#") {
		return ErrFormat
	}
	for _, r := range host {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return ErrFormat
		}
	}
	if strings.HasPrefix(addr, "[") {
		ip, err := netip.ParseAddr(host)
		if err != nil || !ip.Is6() {
			return ErrFormat
		}
	} else if strings.Contains(host, "%") {
		return ErrFormat
	}
	for _, ch := range port {
		if ch < '0' || ch > '9' {
			return ErrFormat
		}
	}
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
		return ErrPort
	}
	return nil
}
