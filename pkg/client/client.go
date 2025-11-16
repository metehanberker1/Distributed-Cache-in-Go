package client

import (
	"context"
	"errors"
	"sync"
	"time"

	"flashcache/internal/grpcserver/pb"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type Options struct {
	Addresses      []string      // one or more node addresses
	DialTimeout    time.Duration // default 3s
	CallTimeout    time.Duration // default 3s
}

type Client struct {
	opts  Options
	mu    sync.Mutex
	conns map[string]*grpc.ClientConn
	rr    int // round-robin index
}

func New(opts Options) (*Client, error) {
	if len(opts.Addresses) == 0 { return nil, errors.New("no addresses provided") }
	if opts.DialTimeout <= 0 { opts.DialTimeout = 3 * time.Second }
	if opts.CallTimeout <= 0 { opts.CallTimeout = 3 * time.Second }
	return &Client{opts: opts, conns: make(map[string]*grpc.ClientConn)}, nil
}

func (c *Client) Close() {
	c.mu.Lock(); defer c.mu.Unlock()
	for k, cc := range c.conns { _ = cc.Close(); delete(c.conns, k) }
}

func (c *Client) getConn(addr string) (*grpc.ClientConn, error) {
	c.mu.Lock(); defer c.mu.Unlock()
	if cc, ok := c.conns[addr]; ok { return cc, nil }
	ctx, cancel := context.WithTimeout(context.Background(), c.opts.DialTimeout)
	defer cancel()
	cc, err := grpc.DialContext(ctx, addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil { return nil, err }
	c.conns[addr] = cc
	return cc, nil
}

func (c *Client) nextAddr() string {
	c.mu.Lock(); defer c.mu.Unlock()
	addr := c.opts.Addresses[c.rr%len(c.opts.Addresses)]
	c.rr++
	return addr
}

func (c *Client) withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil { ctx = context.Background() }
	return context.WithTimeout(ctx, c.opts.CallTimeout)
}

func (c *Client) clientFor(addr string) (pb.FlashCacheClient, error) {
	cc, err := c.getConn(addr)
	if err != nil { return nil, err }
	return pb.NewFlashCacheClient(cc), nil
}

// API

func (c *Client) Set(ctx context.Context, key string, value []byte, ttlSeconds int64) error {
	ctx, cancel := c.withTimeout(ctx); defer cancel()
	cli, err := c.clientFor(c.nextAddr())
	if err != nil { return err }
	_, err = cli.Set(ctx, &pb.SetRequest{Key: key, Value: value, TtlSeconds: ttlSeconds})
	return err
}

func (c *Client) Get(ctx context.Context, key string) (value []byte, found bool, err error) {
	ctx, cancel := c.withTimeout(ctx); defer cancel()
	cli, err := c.clientFor(c.nextAddr())
	if err != nil { return nil, false, err }
	resp, err := cli.Get(ctx, &pb.GetRequest{Key: key})
	if err != nil { return nil, false, err }
	return resp.GetValue(), resp.GetFound(), nil
}

func (c *Client) Delete(ctx context.Context, key string) error {
	ctx, cancel := c.withTimeout(ctx); defer cancel()
	cli, err := c.clientFor(c.nextAddr())
	if err != nil { return err }
	_, err = cli.Delete(ctx, &pb.DeleteRequest{Key: key})
	return err
}

func (c *Client) MultiGet(ctx context.Context, keys []string) (items map[string][]byte, err error) {
	ctx, cancel := c.withTimeout(ctx); defer cancel()
	cli, err := c.clientFor(c.nextAddr())
	if err != nil { return nil, err }
	resp, err := cli.MultiGet(ctx, &pb.MultiGetRequest{Keys: keys})
	if err != nil { return nil, err }
	out := make(map[string][]byte, len(resp.GetItems()))
	for _, it := range resp.GetItems() { if it.GetFound() { out[it.GetKey()] = it.GetValue() } }
	return out, nil
}

func (c *Client) MultiSet(ctx context.Context, items map[string][]byte, ttlSeconds int64) (statuses map[string]error, err error) {
	ctx, cancel := c.withTimeout(ctx); defer cancel()
	cli, err := c.clientFor(c.nextAddr())
	if err != nil { return nil, err }
	arr := make([]*pb.KeyValue, 0, len(items))
	for k, v := range items { arr = append(arr, &pb.KeyValue{Key: k, Value: v}) }
	resp, err := cli.MultiSet(ctx, &pb.MultiSetRequest{Items: arr, TtlSeconds: ttlSeconds})
	if err != nil { return nil, err }
	res := make(map[string]error, len(resp.GetStatuses()))
	for _, st := range resp.GetStatuses() { if st.GetOk() { res[st.GetKey()] = nil } else { res[st.GetKey()] = errors.New(st.GetError()) } }
	return res, nil
}

func (c *Client) Increment(ctx context.Context, key string, delta int64, ttlSeconds int64) (int64, error) {
	ctx, cancel := c.withTimeout(ctx); defer cancel()
	cli, err := c.clientFor(c.nextAddr())
	if err != nil { return 0, err }
	resp, err := cli.Increment(ctx, &pb.IncrementRequest{Key: key, Delta: delta, TtlSeconds: ttlSeconds})
	if err != nil { return 0, err }
	return resp.GetValue(), nil
}
