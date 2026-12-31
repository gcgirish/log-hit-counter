package main

import (
	"bytes"
	"cmp"
	"maps"
	"slices"
	"strings"
	"time"
)

const topPaths = 20

// parseLog validates one log line. It returns the normalized path, written
// into dst's backing array to avoid allocating, and the latency in ms.
// Ex: 2026-12-01T00:00:00Z GET /api/orders/225831/items/5453623 200 61ms 58.39.59.248
func parseLog(line, dst []byte) ([]byte, int, bool) {
	dst = dst[:0]

	// Exactly 6 space-separated fields.
	var f [6][]byte
	n := 0
	for field := range bytes.SplitSeq(line, []byte{' '}) {
		if n == len(f) {
			return dst, 0, false
		}
		f[n] = field
		n++
	}
	if n != len(f) {
		return dst, 0, false
	}

	if _, err := time.Parse(time.RFC3339, string(f[0])); err != nil {
		return dst, 0, false
	}

	switch string(f[1]) {
	case "GET", "PUT", "POST", "DELETE", "PATCH":
	default:
		return dst, 0, false
	}

	if !validPath(f[2]) {
		return dst, 0, false
	}

	// A 3-digit HTTP status.
	if status, ok := parseDigits(f[3], 3); !ok || len(f[3]) != 3 || status < 100 || status > 599 {
		return dst, 0, false
	}

	// An integer number of milliseconds, like "61ms".
	num, hasMS := bytes.CutSuffix(f[4], []byte("ms"))
	latency, ok := parseDigits(num, 9)
	if !hasMS || !ok {
		return dst, 0, false
	}

	if !validIPv4(f[5]) {
		return dst, 0, false
	}

	return normalizePath(dst, f[2]), latency, true
}

// validPath reports whether p is an RFC 3986 absolute path: "/" followed by
// segments of unreserved or sub-delim characters, ':', '@' or %XX escapes.
func validPath(p []byte) bool {
	if len(p) == 0 || p[0] != '/' {
		return false
	}
	for i := 0; i < len(p); i++ {
		switch c := p[i]; {
		case c == '/' || isPathChar(c):
		case c == '%' && i+2 < len(p) && isHex(p[i+1]) && isHex(p[i+2]):
			i += 2
		default:
			return false
		}
	}
	return true
}

func isPathChar(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' ||
		strings.IndexByte("-._~!$&'()*+,;=:@", c) >= 0
}

func isHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

// normalizePath appends path to dst with every all-digit segment replaced by
// "{id}". Empty segments are dropped, so "/a//b/" becomes "/a/b".
func normalizePath(dst, path []byte) []byte {
	start := len(dst)
	for seg := range bytes.SplitSeq(path, []byte{'/'}) {
		if len(seg) == 0 {
			continue
		}
		dst = append(dst, '/')
		if _, ok := parseDigits(seg, len(seg)); ok {
			dst = append(dst, "{id}"...)
		} else {
			dst = append(dst, seg...)
		}
	}
	if len(dst) == start {
		dst = append(dst, '/')
	}
	return dst
}

// parseDigits parses 1 to maxLen ASCII digits. maxLen must keep the value
// within int range when it is used.
func parseDigits(b []byte, maxLen int) (int, bool) {
	if len(b) == 0 || len(b) > maxLen {
		return 0, false
	}
	n := 0
	for _, c := range b {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}

// validIPv4 accepts dotted-decimal IPv4 without leading zeros, as
// net.ParseIP does.
func validIPv4(b []byte) bool {
	parts := 0
	for octet := range bytes.SplitSeq(b, []byte{'.'}) {
		parts++
		v, ok := parseDigits(octet, 3)
		if !ok || v > 255 || len(octet) > 1 && octet[0] == '0' {
			return false
		}
	}
	return parts == 4
}

func ComputeResult(s *stats) Result {
	res := Result{
		Lines:        s.lines,
		Valid:        s.valid,
		Malformed:    s.malformed,
		DistintPaths: len(s.paths),
	}

	// Top 20 by hits; ties are broken by path, ascending.
	paths := slices.Collect(maps.Keys(s.paths))
	slices.SortFunc(paths, func(a, b string) int {
		return cmp.Or(cmp.Compare(s.paths[b].count, s.paths[a].count), strings.Compare(a, b))
	})
	for _, p := range paths[:min(topPaths, len(paths))] {
		h := s.paths[p]
		res.Top = append(res.Top, &PathStats{
			Path:   p,
			Count:  h.count,
			P50_ms: h.percentile(50),
			P95_ms: h.percentile(95),
			P99_ms: h.percentile(99),
		})
	}
	return res
}
