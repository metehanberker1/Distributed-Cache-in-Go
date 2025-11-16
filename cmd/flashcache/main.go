package main

import (
	"context"
	"crypto/tls"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"flashcache/internal/cache"
	"flashcache/internal/cluster"
	"flashcache/internal/grpcclient"
	"flashcache/internal/grpcserver"
	"flashcache/internal/grpcserver/pb"
	"flashcache/internal/hashring"
	"flashcache/internal/health"
	"flashcache/internal/metrics"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

func getenv(key, def string) string { if v := os.Getenv(key); v != "" { return v }; return def }

func main() {
	nodeAddr := getenv("NODE_ADDR", ":50051")
	metricsAddr := getenv("METRICS_ADDR", ":9090")
	healthAddr := getenv("HEALTH_ADDR", ":8080")
	maxMem := uint64(2 * 1024 * 1024 * 1024)
	if v := os.Getenv("MAX_MEM_BYTES"); v != "" { if n, err := parseUint(v); err == nil { maxMem = n } }

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	metricsSrv := &http.Server{Addr: metricsAddr, Handler: metrics.Handler(), ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second}
	go func(){ log.Printf("metrics listening on %s", metricsAddr); _ = metricsSrv.ListenAndServe() }()
	h := &http.Server{Addr: healthAddr, Handler: health.Handler()}
	go func(){ log.Printf("health listening on %s", healthAddr); _ = h.ListenAndServe() }()

	c := cache.New(maxMem, 0)
	if v := os.Getenv("MAX_VALUE_BYTES"); v != "" { if n, err := parseUint(v); err == nil { c.SetMaxValueBytes(n) } }
	stopTTL := make(chan struct{})
	c.StartTTLWorker(10*time.Second, stopTTL)

	ring := hashring.NewRing(150)
	addrByNode := map[string]string{}
	pool := grpcclient.NewPool()

	var reg *cluster.Registry
	var elect *cluster.Election
	etcdCSV := os.Getenv("ETCD_ENDPOINTS")
	if etcdCSV != "" {
		endpoints := splitCSV(etcdCSV)
		r, err := cluster.NewRegistry(endpoints)
		if err == nil {
			reg = r
			go reg.Start(ctx, "/flashcache/nodes/", nodeAddr, 30)
			w := cluster.NewWatcher(reg.Cli(), "/flashcache/nodes/")
			_ = w.Sync(ctx, ring, addrByNode)
			var bump cluster.BumpFunc
			if os.Getenv("ENABLE_ELECTION") == "1" {
				el, err := cluster.NewElection(reg.Cli(), "/flashcache/election/", "/flashcache/ring/version")
				if err == nil { elect = el; elect.Run(ctx, nodeAddr); bump = func(){ elect.BumpVersion(ctx) } }
			}
			go w.Run(ctx, ring, addrByNode, bump)
		}
	}
	if len(addrByNode) == 0 { for _, a := range splitCSV(os.Getenv("NODES")) { if a != "" { ring.AddNode(a); addrByNode[a] = a } } }
	ring.AddNode(nodeAddr)
	addrByNode[nodeAddr] = nodeAddr

	var ringVersionFn = func() string { return "local" }
	if elect != nil {
		verKey := "/flashcache/ring/version"
		ringVersionFn = func() string {
			ctx2, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
			defer cancel()
			resp, err := reg.Cli().Get(ctx2, verKey)
			if err != nil || len(resp.Kvs) == 0 { return "local" }
			return string(resp.Kvs[0].Value)
		}
	}

	lis, err := net.Listen("tcp", nodeAddr)
	if err != nil { log.Fatalf("failed to listen: %v", err) }
	var serverOpts []grpc.ServerOption
	if cert, key := os.Getenv("TLS_CERT_FILE"), os.Getenv("TLS_KEY_FILE"); cert != "" && key != "" {
		if creds, err := credentials.NewServerTLSFromFile(cert, key); err == nil { serverOpts = append(serverOpts, grpc.Creds(creds)) } else { log.Printf("warn: TLS not enabled: %v", err) }
	}
	grpcServer := grpc.NewServer(serverOpts...)
	svc := grpcserver.NewService(c, nodeAddr).WithRouting(ring, addrByNode, pool).WithRingVersionProvider(ringVersionFn)
	pb.RegisterFlashCacheServer(grpcServer, svc)
	go func(){ if err := grpcServer.Serve(lis); err != nil { log.Printf("gRPC server error: %v", err) } }()
	log.Printf("node_addr=%s metrics=%s health=%s nodes=%v", nodeAddr, metricsAddr, healthAddr, addrByNode)

	metrics.Init(nodeAddr)

	<-ctx.Done()
	grpcServer.GracefulStop()
	_ = metricsSrv.Shutdown(context.Background())
	_ = h.Shutdown(context.Background())
	close(stopTTL)
	if elect != nil { _ = elect.Close() }
	if reg != nil { _ = reg.Unregister(context.Background()) }
}

func parseUint(s string) (uint64, error) { var n uint64; for i := 0; i < len(s); i++ { ch := s[i]; if ch < '0' || ch > '9' { return 0, os.ErrInvalid }; n = n*10 + uint64(ch-'0') }; return n, nil }
func splitCSV(s string) []string { if s == "" { return nil }; parts := strings.Split(s, ","); for i := range parts { parts[i] = strings.TrimSpace(parts[i]) }; return parts }

func tlsLoad(certFile, keyFile string) (credentials.TransportCredentials, error) {
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil { return nil, err }
	cfg := &tls.Config{Certificates: []tls.Certificate{cert}}
	return credentials.NewTLS(cfg), nil
}
