package grpcserver

import (
	"context"
	"strconv"
	"time"

	"flashcache/internal/cache"
	"flashcache/internal/grpcclient"
	"flashcache/internal/grpcserver/pb"
	"flashcache/internal/hashring"
	"flashcache/internal/metrics"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type Service struct {
	pb.UnimplementedFlashCacheServer
	cache       *cache.Cache
	localID     string
	ring        *hashring.Ring
	addrByNode  map[string]string // nodeID -> addr
	pool        *grpcclient.Pool
	ringVersion func() string
}

func NewService(c *cache.Cache, localID string) *Service { return &Service{cache: c, localID: localID, ringVersion: func() string { return "local" }} }

func (s *Service) WithRouting(r *hashring.Ring, addrByNode map[string]string, pool *grpcclient.Pool) *Service {
	s.ring = r; s.addrByNode = addrByNode; s.pool = pool; return s
}

func (s *Service) WithRingVersionProvider(f func() string) *Service { s.ringVersion = f; return s }

func (s *Service) ownerOf(key string) string {
	if s.ring == nil { return s.localID }
	n, ok := s.ring.GetNodeForKey(key)
	if !ok { return s.localID }
	return n
}

func (s *Service) forwardClient(node string) (pb.FlashCacheClient, error) {
	addr := s.addrByNode[node]
	cc, err := s.pool.Get(addr)
	if err != nil { return nil, err }
	return pb.NewFlashCacheClient(cc), nil
}

func validateKey(key string) error {
	if key == "" { return status.Error(codes.InvalidArgument, "key must be non-empty") }
	return nil
}

func validateTTL(ttlSeconds int64) error {
	if ttlSeconds < 0 { return status.Error(codes.InvalidArgument, "ttl_seconds must be >= 0") }
	return nil
}

func isNearFull(c *cache.Cache) bool {
	st := c.Stats()
	return st.MemoryMaxBytes > 0 && st.MemoryUsedBytes*100 >= st.MemoryMaxBytes*90
}

func setRetryAfter(ctx context.Context, ms int) { _ = grpc.SetHeader(ctx, metadata.Pairs("retry-after-ms", strconv.Itoa(ms))) }

func (s *Service) Get(ctx context.Context, req *pb.GetRequest) (*pb.GetResponse, error) {
	defer metrics.TimeOp(s.localID, "Get")()
	metrics.IncRequest(s.localID, "Get")
	if err := validateKey(req.GetKey()); err != nil { return nil, err }
	owner := s.ownerOf(req.GetKey())
	if owner != s.localID && s.pool != nil { if cli, err := s.forwardClient(owner); err == nil { metrics.IncForwarded(s.localID, "Get"); return cli.Get(ctx, req) } }
	if v, ok := s.cache.Get(req.GetKey()); ok { metrics.IncHit(s.localID); return &pb.GetResponse{Found: true, Value: v}, nil }
	metrics.IncMiss(s.localID); return &pb.GetResponse{Found: false}, nil
}

func (s *Service) Set(ctx context.Context, req *pb.SetRequest) (*pb.SetResponse, error) {
	defer metrics.TimeOp(s.localID, "Set")()
	metrics.IncRequest(s.localID, "Set")
	if err := validateKey(req.GetKey()); err != nil { return nil, err }
	if err := validateTTL(req.GetTtlSeconds()); err != nil { return nil, err }
	if mv := s.cache.MaxValueBytes(); mv > 0 && uint64(len(req.GetValue())) > mv { setRetryAfter(ctx, 1000); return nil, status.Error(codes.ResourceExhausted, "value too large for cache") }
	if isNearFull(s.cache) { setRetryAfter(ctx, 200); return nil, status.Error(codes.ResourceExhausted, "backpressure: memory high") }
	owner := s.ownerOf(req.GetKey())
	if owner != s.localID && s.pool != nil { if cli, err := s.forwardClient(owner); err == nil { metrics.IncForwarded(s.localID, "Set"); return cli.Set(ctx, req) } }
	var ttl time.Duration
	if req.GetTtlSeconds() > 0 { ttl = time.Duration(req.GetTtlSeconds()) * time.Second }
	if err := s.cache.Set(req.GetKey(), req.GetValue(), ttl); err != nil { if errorsIsCapacity(err) || errorsIsTooLarge(err) { setRetryAfter(ctx, 1000); return nil, status.Error(codes.ResourceExhausted, err.Error()) }; return nil, status.Error(codes.Internal, err.Error()) }
	st := s.cache.Stats(); metrics.SetNodeStats(s.localID, metrics.NodeStats{MemoryUsed: st.MemoryUsedBytes, MemoryMax: st.MemoryMaxBytes, Keys: st.KeysCount, Evictions: st.EvictionCount})
	return &pb.SetResponse{}, nil
}

func (s *Service) Delete(ctx context.Context, req *pb.DeleteRequest) (*pb.DeleteResponse, error) {
	defer metrics.TimeOp(s.localID, "Delete")()
	metrics.IncRequest(s.localID, "Delete")
	if err := validateKey(req.GetKey()); err != nil { return nil, err }
	owner := s.ownerOf(req.GetKey())
	if owner != s.localID && s.pool != nil { if cli, err := s.forwardClient(owner); err == nil { metrics.IncForwarded(s.localID, "Delete"); return cli.Delete(ctx, req) } }
	s.cache.Delete(req.GetKey())
	st := s.cache.Stats(); metrics.SetNodeStats(s.localID, metrics.NodeStats{MemoryUsed: st.MemoryUsedBytes, MemoryMax: st.MemoryMaxBytes, Keys: st.KeysCount, Evictions: st.EvictionCount})
	return &pb.DeleteResponse{}, nil
}

func (s *Service) MultiGet(ctx context.Context, req *pb.MultiGetRequest) (*pb.MultiGetResponse, error) {
	defer metrics.TimeOp(s.localID, "MultiGet")()
	metrics.IncRequest(s.localID, "MultiGet")
	items := make([]*pb.MultiGetItem, len(req.GetKeys()))
	for i, k := range req.GetKeys() {
		if err := validateKey(k); err != nil { items[i] = &pb.MultiGetItem{Key: k, Found: false}; continue }
		owner := s.ownerOf(k)
		if owner != s.localID && s.pool != nil { if cli, err := s.forwardClient(owner); err == nil { metrics.IncForwarded(s.localID, "MultiGet"); if resp, ferr := cli.Get(ctx, &pb.GetRequest{Key: k}); ferr == nil && resp != nil { items[i] = &pb.MultiGetItem{Key: k, Found: resp.GetFound(), Value: resp.GetValue()}; continue } } }
		if v, ok := s.cache.Get(k); ok { items[i] = &pb.MultiGetItem{Key: k, Found: true, Value: v} } else { items[i] = &pb.MultiGetItem{Key: k, Found: false} }
	}
	return &pb.MultiGetResponse{Items: items}, nil
}

func (s *Service) MultiSet(ctx context.Context, req *pb.MultiSetRequest) (*pb.MultiSetResponse, error) {
	defer metrics.TimeOp(s.localID, "MultiSet")()
	metrics.IncRequest(s.localID, "MultiSet")
	if err := validateTTL(req.GetTtlSeconds()); err != nil { return nil, err }
	if isNearFull(s.cache) { setRetryAfter(ctx, 200); statuses := make([]*pb.MultiSetStatus, len(req.GetItems())); for i, kv := range req.GetItems() { statuses[i] = &pb.MultiSetStatus{Key: kv.GetKey(), Ok: false, Error: "backpressure: memory high"} }; return &pb.MultiSetResponse{Statuses: statuses}, nil }
	mv := s.cache.MaxValueBytes()
	statuses := make([]*pb.MultiSetStatus, len(req.GetItems()))
	var ttl time.Duration
	if req.GetTtlSeconds() > 0 { ttl = time.Duration(req.GetTtlSeconds()) * time.Second }
	for i, kv := range req.GetItems() {
		k := kv.GetKey(); if err := validateKey(k); err != nil { statuses[i] = &pb.MultiSetStatus{Key: k, Ok: false, Error: err.Error()}; continue }
		if mv > 0 && uint64(len(kv.GetValue())) > mv { statuses[i] = &pb.MultiSetStatus{Key: k, Ok: false, Error: "value too large for cache"}; continue }
		owner := s.ownerOf(k)
		if owner != s.localID && s.pool != nil { if cli, err := s.forwardClient(owner); err == nil { metrics.IncForwarded(s.localID, "MultiSet"); _, ferr := cli.Set(ctx, &pb.SetRequest{Key: k, Value: kv.GetValue(), TtlSeconds: req.GetTtlSeconds()}); statuses[i] = &pb.MultiSetStatus{Key: k, Ok: ferr == nil}; if ferr != nil { statuses[i].Error = ferr.Error() }; continue } }
		if err := s.cache.Set(k, kv.GetValue(), ttl); err != nil { if errorsIsCapacity(err) || errorsIsTooLarge(err) { setRetryAfter(ctx, 1000) }; statuses[i] = &pb.MultiSetStatus{Key: k, Ok: false, Error: err.Error()} } else { statuses[i] = &pb.MultiSetStatus{Key: k, Ok: true} }
	}
	st := s.cache.Stats(); metrics.SetNodeStats(s.localID, metrics.NodeStats{MemoryUsed: st.MemoryUsedBytes, MemoryMax: st.MemoryMaxBytes, Keys: st.KeysCount, Evictions: st.EvictionCount})
	return &pb.MultiSetResponse{Statuses: statuses}, nil
}

func (s *Service) Increment(ctx context.Context, req *pb.IncrementRequest) (*pb.IncrementResponse, error) {
	defer metrics.TimeOp(s.localID, "Increment")()
	metrics.IncRequest(s.localID, "Increment")
	if err := validateKey(req.GetKey()); err != nil { return nil, err }
	if err := validateTTL(req.GetTtlSeconds()); err != nil { return nil, err }
	if isNearFull(s.cache) { setRetryAfter(ctx, 200); return nil, status.Error(codes.ResourceExhausted, "backpressure: memory high") }
	owner := s.ownerOf(req.GetKey())
	if owner != s.localID && s.pool != nil { if cli, err := s.forwardClient(owner); err == nil { metrics.IncForwarded(s.localID, "Increment"); return cli.Increment(ctx, req) } }
	var ttl time.Duration
	if req.GetTtlSeconds() > 0 { ttl = time.Duration(req.GetTtlSeconds()) * time.Second }
	v, err := s.cache.IncrementInt64(req.GetKey(), req.GetDelta(), ttl)
	if err != nil { setRetryAfter(ctx, 1000); return nil, status.Error(codes.ResourceExhausted, err.Error()) }
	st := s.cache.Stats(); metrics.SetNodeStats(s.localID, metrics.NodeStats{MemoryUsed: st.MemoryUsedBytes, MemoryMax: st.MemoryMaxBytes, Keys: st.KeysCount, Evictions: st.EvictionCount})
	return &pb.IncrementResponse{Value: v}, nil
}

func (s *Service) GetStats(ctx context.Context, _ *pb.GetStatsRequest) (*pb.GetStatsResponse, error) {
	st := s.cache.Stats(); metrics.SetNodeStats(s.localID, metrics.NodeStats{MemoryUsed: st.MemoryUsedBytes, MemoryMax: st.MemoryMaxBytes, Keys: st.KeysCount, Evictions: st.EvictionCount}); return &pb.GetStatsResponse{HitCount: st.HitCount, MissCount: st.MissCount, EvictionCount: st.EvictionCount, MemoryUsedBytes: st.MemoryUsedBytes, MemoryMaxBytes: st.MemoryMaxBytes, KeysCount: st.KeysCount, ForwardedRequestsCount: st.ForwardedRequestsCount}, nil
}

func (s *Service) HealthCheck(ctx context.Context, _ *pb.HealthCheckRequest) (*pb.HealthCheckResponse, error) { return &pb.HealthCheckResponse{Status: "healthy", NodeId: s.localID, RingVersion: s.ringVersion()}, nil }

// helpers to map cache errors
func errorsIsTooLarge(err error) bool { return err != nil && err.Error() == "value too large for cache" }
func errorsIsCapacity(err error) bool { return err != nil && err.Error() == "cache capacity full" }
