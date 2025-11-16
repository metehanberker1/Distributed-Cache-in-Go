package chaos

import (
	"context"
	"net"
	"os"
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

func startNode(t *testing.T, addr string, peers []string) (stop func()) {
	t.Helper()
	c := cache.New(1<<20, 0)
	ring := hashring.NewRing(64)
	addrByNode := map[string]string{}
	for _, a := range peers { ring.AddNode(a); addrByNode[a] = a }
	pool := grpcclient.NewPool()
	lis, err := net.Listen("tcp", addr)
	if err != nil { t.Fatalf("listen: %v", err) }
	s := grpc.NewServer()
	svc := grpcserver.NewService(c, addr).WithRouting(ring, addrByNode, pool)
	pb.RegisterFlashCacheServer(s, svc)
	go s.Serve(lis)
	return func(){ s.Stop(); _ = lis.Close(); pool.CloseAll() }
}

func TestNodeKill_NoHang_ReturnsQuickly(t *testing.T) {
	n1 := ":52051"; n2 := ":52052"
	stop1 := startNode(t, n1, []string{n1,n2}); defer stop1()
	stop2 := startNode(t, n2, []string{n1,n2})
	// Set a key via node1
	cc1, _ := grpc.DialContext(context.Background(), n1, grpc.WithTransportCredentials(insecure.NewCredentials()))
	defer cc1.Close()
	cli1 := pb.NewFlashCacheClient(cc1)
	_, _ = cli1.Set(context.Background(), &pb.SetRequest{Key: "chaos:k", Value: []byte("v"), TtlSeconds: 60})
	// Kill node1
	stop2() // stop node2 to increase chance owner is killed; then kill node1
	stop1()
	// Spin up surviving node only
	survive := startNode(t, n2, []string{n2}); defer survive()
	// Attempt Get via surviving node with timeout; should return quickly (found or miss) not hang
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	cc2, _ := grpc.DialContext(ctx, n2, grpc.WithTransportCredentials(insecure.NewCredentials()))
	defer cc2.Close()
	cli2 := pb.NewFlashCacheClient(cc2)
	_, err := cli2.Get(ctx, &pb.GetRequest{Key: "chaos:k"})
	if err != nil && ctx.Err() == context.DeadlineExceeded { t.Fatalf("get hung under node kill") }
}

func TestEtcdOutage_Skeleton(t *testing.T) {
	if os.Getenv("ETCD_ENDPOINTS") == "" {
		t.Skip("set ETCD_ENDPOINTS to run etcd outage chaos test")
	}
	// TODO: Implement: start node with real etcd, stop etcd process or block port, assert server continues serving local cache.
}
