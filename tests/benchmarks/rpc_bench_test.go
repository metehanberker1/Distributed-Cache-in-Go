package benchmarks

import (
	"context"
	"net"
	"sort"
	"testing"
	"time"

	"flashcache/internal/cache"
	"flashcache/internal/grpcclient"
	"flashcache/internal/grpcserver"
	"flashcache/internal/grpcserver/pb"
	"flashcache/internal/hashring"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func startBenchNode(b *testing.B, addr string) func() {
	c := cache.New(1<<26, 0)
	ring := hashring.NewRing(64)
	ring.AddNode(addr)
	addrByNode := map[string]string{addr: addr}
	pool := grpcclient.NewPool()
	lis, err := net.Listen("tcp", addr)
	if err != nil { b.Fatalf("listen: %v", err) }
	s := grpc.NewServer()
	svc := grpcserver.NewService(c, addr).WithRouting(ring, addrByNode, pool)
	pb.RegisterFlashCacheServer(s, svc)
	go s.Serve(lis)
	return func(){ s.Stop(); _ = lis.Close(); pool.CloseAll() }
}

func BenchmarkRPCSetGetLatency(b *testing.B) {
	addr := ":53051"
	stop := startBenchNode(b, addr)
	defer stop()
	cc, err := grpc.DialContext(context.Background(), addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil { b.Fatalf("dial: %v", err) }
	defer cc.Close()
	cli := pb.NewFlashCacheClient(cc)
	// Warmup
	_, _ = cli.Set(context.Background(), &pb.SetRequest{Key: "w", Value: []byte("x"), TtlSeconds: 60})
	// Measure Get latency percentiles
	durs := make([]time.Duration, b.N)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		k := itoa2(i)
		_, _ = cli.Set(context.Background(), &pb.SetRequest{Key: k, Value: []byte("x"), TtlSeconds: 60})
		start := time.Now()
		_, _ = cli.Get(context.Background(), &pb.GetRequest{Key: k})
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

func itoa2(n int) string { if n == 0 { return "0" }; neg := n < 0; if neg { n = -n }; b := []byte{}; for n > 0 { b = append([]byte{byte('0'+n%10)}, b...); n/=10 }; if neg { b = append([]byte{'-'}, b...) }; return string(b) }
