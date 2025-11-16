package benchmarks

import (
	"sort"
	"testing"
	"time"

	"flashcache/internal/cache"
)

func BenchmarkCacheSet(b *testing.B) {
	c := cache.New(1<<26, 0)
	val := make([]byte, 128)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		k := itoa(i)
		_ = c.Set(k, val, 0)
	}
}

func BenchmarkCacheGet(b *testing.B) {
	c := cache.New(1<<26, 0)
	val := make([]byte, 128)
	for i := 0; i < 100000; i++ { _ = c.Set(itoa(i), val, 0) }
	b.ResetTimer()
	for i := 0; i < b.N; i++ { _ , _ = c.Get(itoa(i%100000)) }
}

func BenchmarkCacheGetLatencyPercentiles(b *testing.B) {
	c := cache.New(1<<26, 0)
	val := make([]byte, 128)
	for i := 0; i < 100000; i++ { _ = c.Set(itoa(i), val, 0) }
	durs := make([]time.Duration, b.N)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		start := time.Now()
		_, _ = c.Get(itoa(i%100000))
		durs[i] = time.Since(start)
	}
	b.StopTimer()
	sort.Slice(durs, func(i, j int) bool { return durs[i] < durs[j] })
	p50 := float64(durs[len(durs)/2].Nanoseconds()) / 1e6
	p95 := float64(durs[int(float64(len(durs))*0.95)].Nanoseconds()) / 1e6
	p99 := float64(durs[int(float64(len(durs))*0.99)].Nanoseconds()) / 1e6
	b.ReportMetric(p50, "p50_ms")
	b.ReportMetric(p95, "p95_ms")
	b.ReportMetric(p99, "p99_ms")
}

func itoa(n int) string { if n == 0 { return "0" }; neg := n < 0; if neg { n = -n }; b := []byte{}; for n > 0 { b = append([]byte{byte('0'+n%10)}, b...); n/=10 }; if neg { b = append([]byte{'-'}, b...) }; return string(b) }
