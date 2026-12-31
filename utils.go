package main

import (
	"cmp"
	"fmt"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cuberat-go/percentiles"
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
			if _, err := strconv.ParseInt(v, 10, 32); err == nil {
				out = append(out, "{id}")
			} else {
				out = append(out, v)
			}
		}
	}
	res := "/" + strings.Join(out, "/")
	fmt.Printf("result path: %v\n", res)
	return res, nil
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

	// validate http status code
	val, err := strconv.Atoi(out[3])
	if err != nil {
		return "", 0, fmt.Errorf("http status code not an integer")
	}
	if val < 100 || val > 599 {
		return "", 0, fmt.Errorf("http status code out of range")
	}

	// Validate latency format
	latency, err := time.ParseDuration(out[4])
	if err != nil {
		return "", 0, fmt.Errorf("not a valid time duration")
	}

	// validate ip address
	ip := net.ParseIP(out[5])
	if ip == nil {
		return "", 0, fmt.Errorf("invalid ip address")
	}

	return normalizedPath, latency.Milliseconds(), nil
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
		return strings.Compare(b.Path, a.Path)
	})

	// Truncate to 20 top entries
	if len(pathStats) > 20 {
		pathStats = pathStats[:20]
	}

	p := percentiles.NewStats()
	for _, v := range pathStats {
		res.Top = append(res.Top, &v)
	}
	for _, v := range res.Top {
		for _, l := range v.latency {
			p.Add(float64(l))
		}
		pcls := p.Percentiles()
		v.P50_ms = p.Percentile(50.0)
		v.P95_ms = pcls[3]
		v.P99_ms = pcls[4]
	}

	return res
}
