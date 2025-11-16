package cluster

import (
	"context"
	"strconv"

	clientv3 "go.etcd.io/etcd/client/v3"
	"go.etcd.io/etcd/client/v3/concurrency"
)

type Election struct {
	sess   *concurrency.Session
	elect  *concurrency.Election
	cli    *clientv3.Client
	verKey string
}

func NewElection(cli *clientv3.Client, electionPrefix, versionKey string) (*Election, error) {
	sess, err := concurrency.NewSession(cli, concurrency.WithTTL(15))
	if err != nil { return nil, err }
	return &Election{sess: sess, elect: concurrency.NewElection(sess, electionPrefix), cli: cli, verKey: versionKey}, nil
}

func (e *Election) Run(ctx context.Context, nodeID string) {
	go func(){ _ = e.elect.Campaign(ctx, nodeID) }()
}

func (e *Election) BumpVersion(ctx context.Context) {
	// Only the leader should write; a simple check by trying to get Leader key (best-effort)
	_, err := e.elect.Leader(ctx)
	if err != nil { return }
	resp, err := e.cli.Get(ctx, e.verKey)
	if err != nil { return }
	var cur int64 = 0
	if len(resp.Kvs) > 0 { n, _ := strconv.ParseInt(string(resp.Kvs[0].Value), 10, 64); cur = n }
	cur++
	_, _ = e.cli.Put(ctx, e.verKey, strconv.FormatInt(cur, 10))
}

func (e *Election) CurrentVersion(ctx context.Context) (string, error) {
	resp, err := e.cli.Get(ctx, e.verKey)
	if err != nil { return "", err }
	if len(resp.Kvs) == 0 { return "0", nil }
	if _, err := strconv.ParseInt(string(resp.Kvs[0].Value), 10, 64); err != nil { return "0", nil }
	return string(resp.Kvs[0].Value), nil
}

func (e *Election) Close() error { if e.sess != nil { return e.sess.Close() }; return nil }
