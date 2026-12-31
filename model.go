package main

import (
	"maps"
	"slices"
	"sync"
)

type PathStats struct {
	Path   string `json:"path"`
	Count  int64  `json:"count"`
	P50_ms int    `json:"p50_ms"`
	P95_ms int    `json:"p95_ms"`
	P99_ms int    `json:"p99_ms"`
}

type Result struct {
	Lines        int64        `json:"lines"`
	Valid        int64        `json:"valid"`
	Malformed    int64        `json:"malformed"`
	DistintPaths int          `json:"distinct_paths"`
	Top          []*PathStats `json:"top"`
}

// maxDenseMS bounds the dense part of a latency histogram. Slower requests
// are counted in a sparse map, so every latency is still counted exactly.
const maxDenseMS = 1 << 16

// latencyHist counts requests per whole millisecond of latency. That gives
// exact percentiles in memory that depends on the range of latencies seen,
// not on the number of requests.
type latencyHist struct {
	count  int64
	dense  []uint64       // dense[ms] is the number of requests that took ms
	sparse map[int]uint64 // latencies of maxDenseMS and above
}

func (h *latencyHist) add(ms int) {
	h.count++
	if ms >= maxDenseMS {
		if h.sparse == nil {
			h.sparse = map[int]uint64{}
		}
		h.sparse[ms]++
		return
	}
	if ms >= len(h.dense) {
		h.dense = append(h.dense, make([]uint64, ms+1-len(h.dense))...)
	}
	h.dense[ms]++
}

func (h *latencyHist) merge(o *latencyHist) {
	h.count += o.count
	if len(o.dense) > len(h.dense) {
		h.dense = append(h.dense, make([]uint64, len(o.dense)-len(h.dense))...)
	}
	for ms, c := range o.dense {
		h.dense[ms] += c
	}
	for ms, c := range o.sparse {
		if h.sparse == nil {
			h.sparse = map[int]uint64{}
		}
		h.sparse[ms] += c
	}
}

// percentile uses the nearest-rank method: the smallest latency with at
// least p% of requests at or below it.
func (h *latencyHist) percentile(p int) int {
	rank := (int64(p)*h.count + 99) / 100
	var seen int64
	for ms, c := range h.dense {
		if seen += int64(c); seen >= rank {
			return ms
		}
	}
	for _, ms := range slices.Sorted(maps.Keys(h.sparse)) {
		if seen += int64(h.sparse[ms]); seen >= rank {
			return ms
		}
	}
	return 0
}

// stats holds one worker's totals. Each worker owns its own, so the hot path
// takes no locks; process merges them once at the end.
type stats struct {
	lines, valid, malformed int64
	paths                   map[string]*latencyHist
}

func newStats() *stats {
	return &stats{paths: map[string]*latencyHist{}}
}

func (s *stats) add(path []byte, ms int) {
	h, ok := s.paths[string(path)] // the lookup does not allocate
	if !ok {
		h = &latencyHist{}
		s.paths[string(path)] = h
	}
	h.add(ms)
}

func (s *stats) merge(o *stats) {
	s.lines += o.lines
	s.valid += o.valid
	s.malformed += o.malformed
	for path, h := range o.paths {
		if mine, ok := s.paths[path]; ok {
			mine.merge(h)
		} else {
			s.paths[path] = h
		}
	}
}

type payload struct {
	data []byte
}

type chunk struct {
	payloads []*payload
}

var chunkPool = sync.Pool{
	New: func() interface{} {
		return &chunk{
			payloads: make([]*payload, 0),
		}
	},
}

func getChunk() *chunk {
	return chunkPool.Get().(*chunk)
}

// releaseChunk returns c to the pool. Its payloads stay in the slice's
// backing array, so nextPayload can reuse them and their buffers instead of
// pooling every line separately.
func releaseChunk(c *chunk) {
	c.payloads = c.payloads[:0]
	chunkPool.Put(c)
}

// nextPayload appends an empty payload to c and returns it, reusing one left
// in c's backing array by an earlier fill when there is one.
func (c *chunk) nextPayload() *payload {
	n := len(c.payloads)
	if n < cap(c.payloads) {
		c.payloads = c.payloads[:n+1]
		if p := c.payloads[n]; p != nil {
			p.data = p.data[:0]
			return p
		}
	} else {
		c.payloads = append(c.payloads, nil)
	}
	p := &payload{}
	c.payloads[n] = p
	return p
}
