package cluster

import clientv3 "go.etcd.io/etcd/client/v3"

func (r *Registry) Cli() *clientv3.Client { return r.cli }
