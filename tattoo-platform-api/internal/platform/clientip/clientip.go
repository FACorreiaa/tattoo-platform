// Package clientip carries the caller's IP address on a context.Context, as requestid
// carries the request id. httpx sets it from Echo's configured IP extractor, which
// trusts X-Forwarded-For only from TRUSTED_PROXIES.
package clientip

import (
	"context"
	"net/netip"
)

type key struct{}

// With returns ctx carrying ip.
func With(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, key{}, ip)
}

// From returns the caller's IP on ctx, or "" when there is none.
func From(ctx context.Context) string {
	ip, _ := ctx.Value(key{}).(string)
	return ip
}

// ipv6Requester is the prefix length one IPv6 caller is counted under. A home or mobile
// line is usually given a whole /64, so a single address would let one caller rotate
// through billions of keys.
const ipv6Requester = 64

// Bucket is the key one caller is limited under, in a form Postgres reads as inet: an
// IPv4 address as itself (an IPv4-mapped IPv6 address counts as the IPv4 one), an IPv6
// address as its /64. Anything that is not a bare address is "".
func Bucket(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return ""
	}
	addr = addr.Unmap()
	if addr.Is4() {
		return addr.String()
	}
	return netip.PrefixFrom(addr.WithZone(""), ipv6Requester).Masked().String()
}

// Caller is the key the caller on ctx is limited under in memory: its Bucket, else its
// address as it is, so that callers whose address is unknown share one.
func Caller(ctx context.Context) string {
	ip := From(ctx)
	if bucket := Bucket(ip); bucket != "" {
		return bucket
	}
	return ip
}
