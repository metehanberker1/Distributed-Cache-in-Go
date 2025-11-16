package hashring

import (
	"sort"
	"sync"
)

type vnode struct {
	pos  uint64
	node string // physical node id or address
}

type Ring struct {
	mu         sync.RWMutex
	vnodes     int
	points     []vnode       // sorted by pos
	seen       map[string]struct{}
}

func NewRing(vnodes int) *Ring {
	if vnodes <= 0 { vnodes = 150 }
	return &Ring{vnodes: vnodes, points: []vnode{}, seen: map[string]struct{}{}}
}

func (r *Ring) AddNode(nodeID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.seen[nodeID]; ok { return }
	r.seen[nodeID] = struct{}{}
	for i := 0; i < r.vnodes; i++ {
		p := Hash64(nodeID + "#" + itoa(i))
		r.points = append(r.points, vnode{pos: p, node: nodeID})
	}
	sort.Slice(r.points, func(i, j int) bool { return r.points[i].pos < r.points[j].pos })
}

func (r *Ring) RemoveNode(nodeID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.seen[nodeID]; !ok { return }
	delete(r.seen, nodeID)
	out := r.points[:0]
	for _, v := range r.points {
		if v.node != nodeID { out = append(out, v) }
	}
	r.points = out
}

func (r *Ring) GetNodeForKey(key string) (string, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if len(r.points) == 0 { return "", false }
	h := Hash64(key)
	idx := sort.Search(len(r.points), func(i int) bool { return r.points[i].pos >= h })
	if idx == len(r.points) { idx = 0 }
	return r.points[idx].node, true
}

// itoa: small int to decimal string without fmt
func itoa(n int) string {
	if n == 0 { return "0" }
	neg := false
	if n < 0 { neg = true; n = -n }
	buf := make([]byte, 0, 12)
	for n > 0 { buf = append([]byte{byte('0' + n%10)}, buf...); n/=10 }
	if neg { buf = append([]byte{'-'}, buf...) }
	return string(buf)
}
