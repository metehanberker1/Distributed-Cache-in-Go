package metrics

import (
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	nodeLabel string

	RequestsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{Name: "flashcache_requests_total", Help: "Total requests by method and node"},
		[]string{"node","method"},
	)

	LatencySeconds = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{Name: "flashcache_latency_seconds", Help: "Request latency by method and node", Buckets: prometheus.DefBuckets},
		[]string{"node","method"},
	)

	HitsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{Name: "flashcache_cache_hits_total", Help: "Cache hits by node"}, []string{"node"})
	MissesTotal = prometheus.NewCounterVec(prometheus.CounterOpts{Name: "flashcache_cache_misses_total", Help: "Cache misses by node"}, []string{"node"})

	ForwardedByMethod = prometheus.NewCounterVec(prometheus.CounterOpts{Name: "flashcache_forwarded_requests_total", Help: "Forwarded requests by node and method"}, []string{"node","method"})

	MemoryUsedBytes = prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: "flashcache_memory_used_bytes", Help: "Memory used by node"}, []string{"node"})
	MemoryMaxBytes = prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: "flashcache_memory_max_bytes", Help: "Memory max by node"}, []string{"node"})
	KeysCount = prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: "flashcache_keys_count", Help: "Keys count by node"}, []string{"node"})
	EvictionCount = prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: "flashcache_eviction_count", Help: "Evictions cumulative by node"}, []string{"node"})
)

func init() {
	prometheus.MustRegister(RequestsTotal, LatencySeconds, HitsTotal, MissesTotal, ForwardedByMethod, MemoryUsedBytes, MemoryMaxBytes, KeysCount, EvictionCount)
}

func Init(node string) { nodeLabel = node }

func Handler() http.Handler { return promhttp.Handler() }

func TimeOp(node, method string) func() {
	start := time.Now()
	return func() { LatencySeconds.WithLabelValues(node, method).Observe(time.Since(start).Seconds()) }
}

func IncRequest(node, method string) { RequestsTotal.WithLabelValues(node, method).Inc() }
func IncHit(node string) { HitsTotal.WithLabelValues(node).Inc() }
func IncMiss(node string) { MissesTotal.WithLabelValues(node).Inc() }
func IncForwarded(node, method string) { ForwardedByMethod.WithLabelValues(node, method).Inc() }

type NodeStats struct {
	MemoryUsed uint64
	MemoryMax  uint64
	Keys       uint64
	Evictions  uint64
}

func SetNodeStats(node string, st NodeStats) {
	MemoryUsedBytes.WithLabelValues(node).Set(float64(st.MemoryUsed))
	MemoryMaxBytes.WithLabelValues(node).Set(float64(st.MemoryMax))
	KeysCount.WithLabelValues(node).Set(float64(st.Keys))
	EvictionCount.WithLabelValues(node).Set(float64(st.Evictions))
}
