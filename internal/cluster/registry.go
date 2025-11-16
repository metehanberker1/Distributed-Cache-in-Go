package cluster

import (
	"context"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"
)

type Registry struct {
	cli    *clientv3.Client
	lease  clientv3.LeaseID
	key    string
}

func NewRegistry(endpoints []string) (*Registry, error) {
	cli, err := clientv3.New(clientv3.Config{Endpoints: endpoints, DialTimeout: 5 * time.Second})
	if err != nil { return nil, err }
	return &Registry{cli: cli}, nil
}

// Start registers the node and maintains keepalive with automatic reconnect/backoff.
func (r *Registry) Start(ctx context.Context, prefix, nodeAddr string, ttlSeconds int64) {
	backoff := time.Second
	r.key = prefix + nodeAddr
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		// Create lease
		leaseResp, err := r.cli.Grant(ctx, ttlSeconds)
		if err != nil { time.Sleep(backoff); backoff = minDur(backoff*2, 30*time.Second); continue }
		r.lease = leaseResp.ID
		// Put key with lease
		if _, err := r.cli.Put(ctx, r.key, nodeAddr, clientv3.WithLease(r.lease)); err != nil { time.Sleep(backoff); backoff = minDur(backoff*2, 30*time.Second); continue }
		// KeepAlive loop
		kaCh, err := r.cli.KeepAlive(ctx, r.lease)
		if err != nil { time.Sleep(backoff); backoff = minDur(backoff*2, 30*time.Second); continue }
		backoff = time.Second
		alive := true
		for alive {
			select {
			case <-ctx.Done():
				_ = r.Unregister(context.Background())
				return
			case _, ok := <-kaCh:
				if !ok { alive = false }
			}
		}
		// fallthrough to reconnect with backoff
		time.Sleep(backoff)
		backoff = minDur(backoff*2, 30*time.Second)
	}
}

func (r *Registry) Unregister(ctx context.Context) error {
	if r.key != "" {
		_, _ = r.cli.Delete(ctx, r.key)
	}
	if r.lease != 0 {
		_, _ = r.cli.Revoke(ctx, r.lease)
	}
	return r.cli.Close()
}

func minDur(a, b time.Duration) time.Duration { if a < b { return a }; return b }
