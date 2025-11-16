package chaos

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

func startSolo(t *testing.T, addr string, ring *hashring.Ring, addrByNode map[string]string) (stop func()) {
	c := cache.New(1<<20, 0)
	pool := grpcclient.NewPool()
	lis, err := net.Listen("tcp", addr)
	if err != nil { t.Fatalf("listen: %v", err) }
	s := grpc.NewServer()
	pb.RegisterFlashCacheServer(s, grpcserver.NewService(c, addr).WithRouting(ring, addrByNode, pool))
	go s.Serve(lis)
	return func(){ s.Stop(); _ = lis.Close(); pool.CloseAll() }
}

func TestNetworkPartition_UnreachableOwnerReturnsQuickly(t *testing.T) {
	live := ":56051"
	dead := ":56052" // we won't start this
	ring := hashring.NewRing(64)
	ring.AddNode(live); ring.AddNode(dead)
	addrByNode := map[string]string{live: live, dead: dead}
	stop := startSolo(t, live, ring, addrByNode)
	defer stop()
	// Find a key that maps to the dead node
	key := "p:0"
	for i := 0; i < 100000; i++ { k := "p:" + itoa(i); if n, _ := ring.GetNodeForKey(k); n == dead { key = k; break } }
	cc, _ := grpc.DialContext(context.Background(), live, grpc.WithTransportCredentials(insecure.NewCredentials()))
	defer cc.Close()
	cli := pb.NewFlashCacheClient(cc)
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	_, err := cli.Get(ctx, &pb.GetRequest{Key: key})
	if err != nil && ctx.Err() == context.DeadlineExceeded { t.Fatalf("get hung when owner unreachable") }
}

func itoa(n int) string { if n == 0 { return "0" }; neg := n < 0; if neg { n = -n }; b := []byte{}; for n > 0 { b = append([]byte{byte('0'+n%10)}, b...); n/=10 }; if neg { b = append([]byte{'-'}, b...) }; return string(b) }
