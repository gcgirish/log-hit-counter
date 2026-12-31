package main

import (
	"sync"
	"sync/atomic"
)

type PathStats struct {
	Path    string  `json:"path"`
	Count   int     `json:"count"`
	P50_ms  float64 `json:"p50_ms"`
	P95_ms  float64 `json:"p95_ms"`
	P99_ms  float64 `json:"p99_ms"`
	latency []int
}

type Result struct {
	Lines        int          `json:"lines"`
	Valid        int          `json:"valid"`
	Malformed    int          `json:"malformed"`
	DistintPaths int          `json:"distinct_paths"`
	Top          []*PathStats `json:"top"`
}

type payload struct {
	data []byte
}

type chunk struct {
	payloads []*payload
}

var payloadPool = sync.Pool{
	New: func() interface{} {
		return &payload{}
	},
}

var chunkPool = sync.Pool{
	New: func() interface{} {
		return &chunk{
			payloads: make([]*payload, 0),
		}
	},
}

var PathStatsMap map[string]*PathStats
var MuMap sync.RWMutex

var totalLines atomic.Int32
var validLines atomic.Int32
var malformedLines atomic.Int32

func UpdatePathStats(path string, latency int) {
	MuMap.Lock()
	defer MuMap.Unlock()
	if _, ok := PathStatsMap[path]; !ok {
		PathStatsMap[path] = &PathStats{
			Path:    path,
			latency: make([]int, 0),
		}
	}
	PathStatsMap[path].Count++
	PathStatsMap[path].latency = append(PathStatsMap[path].latency, latency)
}

func getPayload() *payload {
	return payloadPool.Get().(*payload)
}

func releasePayload(p *payload) {
	p.data = p.data[:0]
	payloadPool.Put(p)
}

func getChunk() *chunk {
	return chunkPool.Get().(*chunk)
}

func releaseChunk(c *chunk) {
	c.payloads = c.payloads[:0]
	chunkPool.Put(c)
}
