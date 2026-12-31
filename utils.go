package main

import (
	"cmp"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var rfc3986PathRe = regexp.MustCompile(`^(?:/(?:[A-Za-z0-9\-._~!$&'()*+,;=:@]|%[0-9A-Fa-f]{2})*)+$`)

func normalizePath(path string) (string, error) {

	if !rfc3986PathRe.MatchString(path) {
		return "", fmt.Errorf("URI path not conformant to RFC3986")
	}
	subPath := strings.Split(path, "/")
	out := make([]string, 0)
	for _, v := range subPath {
		if v != "" {
			if allDigits(v) {
				out = append(out, "{id}")
			} else {
				out = append(out, v)
			}
		}
	}
	res := "/" + strings.Join(out, "/")
	return res, nil
}

// allDigits reports whether s is non-empty and only ASCII digits.
func allDigits(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

// parseLog validates log format, and returns normalized path and latency
// Ex: 2026-12-01T00:00:00Z GET /api/orders/225831/items/5453623 200 61ms 58.39.59.248
func parseLog(log string) (string, int64, error) {
	out := strings.Split(log, " ")

	//validate length of descrete items in the logs
	if len(out) != 6 {
		return "", 0, fmt.Errorf("not valid log format")
	}

	// Validate time stamp
	if _, err := time.Parse(time.RFC3339, out[0]); err != nil {
		return "", 0, fmt.Errorf("not RFC3339 time: %v", out[0])
	}

	// Validate HTTP method
	allowedMethods := []string{"GET", "PUT", "POST", "DELETE", "PATCH"}
	if !slices.Contains(allowedMethods, out[1]) {
		return "", 0, fmt.Errorf("not an allowed method: %v", out[1])
	}

	// Validate path
	normalizedPath, err := normalizePath(out[2])
	if err != nil {
		return "", 0, err
	}

	// validate http status code: exactly 3 digits
	if len(out[3]) != 3 || !allDigits(out[3]) {
		return "", 0, fmt.Errorf("http status code not 3 digits")
	}
	val, _ := strconv.Atoi(out[3])
	if val < 100 || val > 599 {
		return "", 0, fmt.Errorf("http status code out of range")
	}

	// Validate latency format: whole milliseconds, like "61ms"
	num, hasMS := strings.CutSuffix(out[4], "ms")
	if !hasMS || !allDigits(num) {
		return "", 0, fmt.Errorf("latency not whole milliseconds")
	}
	latency, err := strconv.ParseInt(num, 10, 64)
	if err != nil {
		return "", 0, fmt.Errorf("latency out of range")
	}

	// validate ip address: IPv4 only
	ip, err := netip.ParseAddr(out[5])
	if err != nil || !ip.Is4() {
		return "", 0, fmt.Errorf("invalid ipv4 address")
	}

	return normalizedPath, latency, nil
}

func ComputeResult() Result {
	MuMap.RLock()
	defer MuMap.RUnlock()
	var res Result

	res.Lines = int(totalLines.Load())
	res.DistintPaths = len(PathStatsMap)
	res.Malformed = int(malformedLines.Load())
	res.Valid = int(validLines.Load())

	pathStats := make([]PathStats, 0)
	for _, v := range PathStatsMap {
		pathStats = append(pathStats, *v)
	}

	// Sort the Path stats. Top 20 by hits, and if there is clash, sort by path
	slices.SortFunc(pathStats, func(a, b PathStats) int {
		res := cmp.Compare(b.Count, a.Count)
		if res != 0 {
			return res
		}
		return strings.Compare(a.Path, b.Path)
	})

	// Truncate to 20 top entries
	if len(pathStats) > 20 {
		pathStats = pathStats[:20]
	}

	for _, v := range pathStats {
		res.Top = append(res.Top, &v)
	}
	for _, v := range res.Top {
		slices.Sort(v.latency)
		v.P50_ms = percentile(v.latency, 50)
		v.P95_ms = percentile(v.latency, 95)
		v.P99_ms = percentile(v.latency, 99)
	}

	return res
}

// percentile uses the nearest-rank method on sorted, non-empty values: the
// smallest value with at least p% of values at or below it.
func percentile(sorted []int, p int) float64 {
	rank := (p*len(sorted) + 99) / 100
	return float64(sorted[rank-1])
}
