package unit

import (
	"context"
	"net"
	"testing"

	"flashcache/internal/cache"
	"flashcache/internal/grpcclient"
	"flashcache/internal/grpcserver"
	"flashcache/internal/grpcserver/pb"
	"flashcache/internal/hashring"
	"flashcache/pkg/client"

	"google.golang.org/grpc"
)

func startOne(t *testing.T, addr string) func() {
	c := cache.New(1<<20, 0)
	ring := hashring.NewRing(64); ring.AddNode(addr)
	addrByNode := map[string]string{addr: addr}
	pool := grpcclient.NewPool()
	lis, err := net.Listen("tcp", addr)
	if err != nil { t.Fatalf("listen: %v", err) }
	s := grpc.NewServer()
	pb.RegisterFlashCacheServer(s, grpcserver.NewService(c, addr).WithRouting(ring, addrByNode, pool))
	go s.Serve(lis)
	return func(){ s.Stop(); _ = lis.Close(); pool.CloseAll() }
}

func TestClientSDK(t *testing.T) {
	addr := ":55051"
	stop := startOne(t, addr); defer stop()
	cli, err := client.New(client.Options{Addresses: []string{addr}})
	if err != nil { t.Fatalf("client: %v", err) }
	defer cli.Close()
	if err := cli.Set(context.Background(), "k", []byte("v"), 60); err != nil { t.Fatalf("set: %v", err) }
	val, found, err := cli.Get(context.Background(), "k")
	if err != nil || !found || string(val) != "v" { t.Fatalf("get mismatch: %v %v %q", err, found, val) }
}
