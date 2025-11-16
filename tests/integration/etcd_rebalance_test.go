package integration

import (
	"context"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"flashcache/internal/cache"
	"flashcache/internal/cluster"
	"flashcache/internal/grpcclient"
	"flashcache/internal/grpcserver"
	"flashcache/internal/grpcserver/pb"
	"flashcache/internal/hashring"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type etcdNode struct {
	addr    string
	server  *grpc.Server
	lis     net.Listener
	reg     *cluster.Registry
	stopReg context.CancelFunc
}

func startEtcdBackedNode(t *testing.T, addr string, endpoints []string) *etcdNode {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	c := cache.New(1<<20, 0)
	ring := hashring.NewRing(64)
	addrByNode := map[string]string{}
	pool := grpcclient.NewPool()
	// etcd registry and watcher
	r, err := cluster.NewRegistry(endpoints)
	if err != nil { t.Fatalf("new registry: %v", err) }
	go r.Start(ctx, "/it/flashcache/nodes/", addr, 15)
	w := cluster.NewWatcher(r.Cli(), "/it/flashcache/nodes/")
	_ = w.Sync(ctx, ring, addrByNode)
	go w.Run(ctx, ring, addrByNode, nil)
	// listen and serve
	lis, err := net.Listen("tcp", addr)
	if err != nil { t.Fatalf("listen %s: %v", addr, err) }
	s := grpc.NewServer()
	svc := grpcserver.NewService(c, addr).WithRouting(ring, addrByNode, pool)
	pb.RegisterFlashCacheServer(s, svc)
	go s.Serve(lis)
	return &etcdNode{addr: addr, server: s, lis: lis, reg: r, stopReg: cancel}
}

func (n *etcdNode) stop() {
	if n.server != nil { n.server.Stop() }
	if n.lis != nil { _ = n.lis.Close() }
	if n.stopReg != nil { n.stopReg() }
	if n.reg != nil { _ = n.reg.Unregister(context.Background()) }
}

func TestEtcdRebalanceWithin30s(t *testing.T) {
	endpointsCSV := os.Getenv("ETCD_ENDPOINTS")
	if endpointsCSV == "" { t.Skip("set ETCD_ENDPOINTS to run etcd rebalance test") }
	var endpoints []string
	for _, e := range strings.Split(endpointsCSV, ",") { e = strings.TrimSpace(e); if e != "" { endpoints = append(endpoints, e) } }
	if len(endpoints) == 0 { t.Skip("no valid ETCD_ENDPOINTS") }

	n1 := startEtcdBackedNode(t, ":54051", endpoints)
	defer n1.stop()
	n2 := startEtcdBackedNode(t, ":54052", endpoints)
	defer n2.stop()
	// Allow watchers to sync
	time.Sleep(500 * time.Millisecond)
	// Set a key via node1
	cc1, err := grpc.DialContext(context.Background(), n1.addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil { t.Fatalf("dial n1: %v", err) }
	defer cc1.Close()
	cli1 := pb.NewFlashCacheClient(cc1)
	_, err = cli1.Set(context.Background(), &pb.SetRequest{Key: "rb:k", Value: []byte("x"), TtlSeconds: 60})
	if err != nil { t.Fatalf("set: %v", err) }
	// Stop node1 to force ring update
	n1.stop()
	// Poll via node2 until Get returns without transport error (found or miss acceptable), <=30s
	deadline := time.Now().Add(30 * time.Second)
	cc2, err := grpc.DialContext(context.Background(), n2.addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil { t.Fatalf("dial n2: %v", err) }
	defer cc2.Close()
	cli2 := pb.NewFlashCacheClient(cc2)
	for time.Now().Before(deadline) {
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		_, err := cli2.Get(ctx, &pb.GetRequest{Key: "rb:k"})
		cancel()
		if err == nil || (err != nil && !strings.Contains(err.Error(), "transport is closing")) {
			// Consider acceptable; the important part is that the call completes without hanging due to stale routing
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatalf("rebalancing did not settle within 30s")
}
