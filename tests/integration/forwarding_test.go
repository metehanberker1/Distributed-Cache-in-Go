package integration

import (
	"context"
	"net"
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

func startNode(t *testing.T, addr string, peers []string) func() {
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
	return func(){ s.Stop(); _ = lis.Close() }
}

func TestForwardingAcrossTwoNodes(t *testing.T) {
	n1 := ":51051"
	n2 := ":51052"
	stop1 := startNode(t, n1, []string{n1,n2})
	defer stop1()
	stop2 := startNode(t, n2, []string{n1,n2})
	defer stop2()
	time.Sleep(100 * time.Millisecond)
	// Connect to node1 client, set a key
	cc1, err := grpc.DialContext(context.Background(), n1, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil { t.Fatalf("dial n1: %v", err) }
	defer cc1.Close()
	cli1 := pb.NewFlashCacheClient(cc1)
	_, err = cli1.Set(context.Background(), &pb.SetRequest{Key: "product:1", Value: []byte("x"), TtlSeconds: 60})
	if err != nil { t.Fatalf("set: %v", err) }
	// Connect to node2 and get the same key (should forward if owned by node1)
	cc2, err := grpc.DialContext(context.Background(), n2, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil { t.Fatalf("dial n2: %v", err) }
	defer cc2.Close()
	cli2 := pb.NewFlashCacheClient(cc2)
	resp, err := cli2.Get(context.Background(), &pb.GetRequest{Key: "product:1"})
	if err != nil { t.Fatalf("get: %v", err) }
	if !resp.GetFound() { t.Fatalf("expected found via forwarding") }
	// MultiGet across keys
	mresp, err := cli2.MultiGet(context.Background(), &pb.MultiGetRequest{Keys: []string{"product:1","missing"}})
	if err != nil { t.Fatalf("multiget: %v", err) }
	if len(mresp.GetItems()) != 2 { t.Fatalf("unexpected multiget items: %d", len(mresp.GetItems())) }
}

func TestMultiSetMultiGetAcrossNodes(t *testing.T) {
	n1 := ":51061"
	n2 := ":51062"
	stop1 := startNode(t, n1, []string{n1,n2}); defer stop1()
	stop2 := startNode(t, n2, []string{n1,n2}); defer stop2()
	time.Sleep(100 * time.Millisecond)
	// Use node1 to MultiSet several keys that will map across nodes
	cc1, err := grpc.DialContext(context.Background(), n1, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil { t.Fatalf("dial n1: %v", err) }
	defer cc1.Close()
	cli1 := pb.NewFlashCacheClient(cc1)
	items := []*pb.KeyValue{
		{Key: "k:1", Value: []byte("v1")},
		{Key: "k:2", Value: []byte("v2")},
		{Key: "k:3", Value: []byte("v3")},
	}
	msResp, err := cli1.MultiSet(context.Background(), &pb.MultiSetRequest{Items: items, TtlSeconds: 60})
	if err != nil { t.Fatalf("multiset: %v", err) }
	if len(msResp.GetStatuses()) != len(items) { t.Fatalf("statuses len mismatch") }
	for _, st := range msResp.GetStatuses() { if !st.GetOk() { t.Fatalf("status not ok for %s: %s", st.GetKey(), st.GetError()) } }
	// Use node2 to MultiGet all keys (should fetch across both nodes transparently)
	cc2, err := grpc.DialContext(context.Background(), n2, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil { t.Fatalf("dial n2: %v", err) }
	defer cc2.Close()
	cli2 := pb.NewFlashCacheClient(cc2)
	mgResp, err := cli2.MultiGet(context.Background(), &pb.MultiGetRequest{Keys: []string{"k:1","k:2","k:3"}})
	if err != nil { t.Fatalf("multiget: %v", err) }
	if len(mgResp.GetItems()) != 3 { t.Fatalf("unexpected items: %d", len(mgResp.GetItems())) }
	found := 0
	for _, it := range mgResp.GetItems() { if it.GetFound() { found++ } }
	if found != 3 { t.Fatalf("expected 3 found, got %d", found) }
}
