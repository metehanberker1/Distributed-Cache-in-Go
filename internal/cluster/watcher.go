package cluster

import (
	"context"
	"strings"
	"time"

	"flashcache/internal/hashring"
	clientv3 "go.etcd.io/etcd/client/v3"
)

type Watcher struct {
	cli    *clientv3.Client
	prefix string
}

type BumpFunc func()

func NewWatcher(cli *clientv3.Client, prefix string) *Watcher { return &Watcher{cli: cli, prefix: prefix} }

// Sync loads current keys into ring and addr map.
func (w *Watcher) Sync(ctx context.Context, ring *hashring.Ring, addrByNode map[string]string) error {
	resp, err := w.cli.Get(ctx, w.prefix, clientv3.WithPrefix())
	if err != nil { return err }
	for _, kv := range resp.Kvs {
		addr := string(kv.Value)
		addrByNode[addr] = addr
		ring.AddNode(addr)
	}
	return nil
}

func (w *Watcher) Run(ctx context.Context, ring *hashring.Ring, addrByNode map[string]string, bump BumpFunc) {
	retry := time.Second
	for {
		wch := w.cli.Watch(ctx, w.prefix, clientv3.WithPrefix())
		for wr := range wch {
			if wr.Err() != nil { break }
			for _, ev := range wr.Events {
				addr := string(ev.Kv.Value)
				if addr == "" { parts := strings.Split(string(ev.Kv.Key), "/"); addr = parts[len(parts)-1] }
				switch ev.Type {
				case clientv3.EventTypePut:
					addrByNode[addr] = addr
					ring.AddNode(addr)
					if bump != nil { bump() }
				case clientv3.EventTypeDelete:
					ring.RemoveNode(addr)
					delete(addrByNode, addr)
					if bump != nil { bump() }
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(retry):
			retry = minDur(retry*2, 30*time.Second)
		}
	}
}
