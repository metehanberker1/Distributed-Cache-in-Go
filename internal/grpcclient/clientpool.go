package grpcclient

import (
	"context"
	"os"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

type Pool struct {
	mu   sync.Mutex
	conns map[string]*grpc.ClientConn // nodeID/address -> conn
}

func NewPool() *Pool { return &Pool{conns: make(map[string]*grpc.ClientConn)} }

func (p *Pool) Get(addr string) (*grpc.ClientConn, error) {
	p.mu.Lock(); defer p.mu.Unlock()
	if c, ok := p.conns[addr]; ok { return c, nil }
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var opts grpc.DialOption
	if os.Getenv("GRPC_TLS") == "1" {
		creds, _ := credentials.NewClientTLSFromFile(os.Getenv("GRPC_TLS_CA"), "")
		if creds == nil { opts = grpc.WithTransportCredentials(credentials.NewClientTLSFromCert(nil, "")) } else { opts = grpc.WithTransportCredentials(creds) }
	} else {
		opts = grpc.WithTransportCredentials(insecure.NewCredentials())
	}
	cc, err := grpc.DialContext(ctx, addr, opts)
	if err != nil { return nil, err }
	p.conns[addr] = cc
	return cc, nil
}

func (p *Pool) CloseAll() { p.mu.Lock(); defer p.mu.Unlock(); for k, c := range p.conns { _ = c.Close(); delete(p.conns, k) } }
