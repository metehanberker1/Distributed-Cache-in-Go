package hashing

import (
	"errors"
	"sort"
	"sync"
)

// HashRing implements consistent hashing with virtual nodes.
// Keys are distributed across physical nodes by hashing them
// and mapping to the next virtual node on the ring clockwise.
type HashRing struct {
	mu               sync.RWMutex
	virtualNodes     []uint64              // Sorted hash values
	nodeMap          map[uint64]string     // hash → physical node ID
	virtualNodeMap   map[string][]uint64    // physical node → virtual node hashes
	virtualNodeCount int                    // Default number of virtual nodes per physical node
}

// RingState contains metadata about the hash ring.
type RingState struct {
	NodeCount       int
	VirtualNodeCount int
	Distribution    map[string]int  // nodeID → key count (estimated)
	Variance        float64          // Distribution variance
}

// NewHashRing creates a new hash ring with the specified number of virtual nodes per physical node.
func NewHashRing(virtualNodeCount int) *HashRing {
	if virtualNodeCount <= 0 {
		virtualNodeCount = 150 // Default
	}
	return &HashRing{
		virtualNodes:     make([]uint64, 0),
		nodeMap:          make(map[uint64]string),
		virtualNodeMap:   make(map[string][]uint64),
		virtualNodeCount: virtualNodeCount,
	}
}

// AddNode adds a physical node to the hash ring with the specified number of virtual nodes.
func (r *HashRing) AddNode(nodeID string, virtualNodes int) error {
	if nodeID == "" {
		return errors.New("nodeID cannot be empty")
	}
	if virtualNodes <= 0 {
		virtualNodes = r.virtualNodeCount
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	// Check if node already exists
	if _, exists := r.virtualNodeMap[nodeID]; exists {
		return errors.New("node already exists")
	}

	// Create virtual nodes for this physical node
	virtualNodeHashes := make([]uint64, 0, virtualNodes)
	for i := 0; i < virtualNodes; i++ {
		hash := HashNode(nodeID, i)
		virtualNodeHashes = append(virtualNodeHashes, hash)
		r.nodeMap[hash] = nodeID
	}

	// Add virtual nodes to sorted slice
	r.virtualNodes = append(r.virtualNodes, virtualNodeHashes...)
	sort.Slice(r.virtualNodes, func(i, j int) bool {
		return r.virtualNodes[i] < r.virtualNodes[j]
	})

	// Store mapping
	r.virtualNodeMap[nodeID] = virtualNodeHashes

	return nil
}

// RemoveNode removes a physical node and all its virtual nodes from the hash ring.
func (r *HashRing) RemoveNode(nodeID string) error {
	if nodeID == "" {
		return errors.New("nodeID cannot be empty")
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	// Get virtual node hashes for this physical node
	virtualNodeHashes, exists := r.virtualNodeMap[nodeID]
	if !exists {
		return errors.New("node does not exist")
	}

	// Remove from nodeMap
	for _, hash := range virtualNodeHashes {
		delete(r.nodeMap, hash)
	}

	// Remove from sorted slice - use a map for O(1) lookup
	removeMap := make(map[uint64]bool)
	for _, hash := range virtualNodeHashes {
		removeMap[hash] = true
	}

	newVirtualNodes := make([]uint64, 0, len(r.virtualNodes)-len(virtualNodeHashes))
	for _, hash := range r.virtualNodes {
		if !removeMap[hash] {
			newVirtualNodes = append(newVirtualNodes, hash)
		}
	}
	r.virtualNodes = newVirtualNodes

	// Remove from virtualNodeMap
	delete(r.virtualNodeMap, nodeID)

	return nil
}

// GetNodeForKey returns the physical node responsible for the given key.
// Uses binary search to find the first virtual node with hash >= key hash.
func (r *HashRing) GetNodeForKey(key string) (string, error) {
	if key == "" {
		return "", errors.New("key cannot be empty")
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	if len(r.virtualNodes) == 0 {
		return "", errors.New("hash ring is empty")
	}

	keyHash := HashKey(key)

	// Binary search for the first virtual node with hash >= keyHash
	idx := sort.Search(len(r.virtualNodes), func(i int) bool {
		return r.virtualNodes[i] >= keyHash
	})

	// If keyHash is greater than all virtual nodes, wrap around to the first node
	if idx == len(r.virtualNodes) {
		idx = 0
	}

	virtualNodeHash := r.virtualNodes[idx]
	nodeID := r.nodeMap[virtualNodeHash]

	return nodeID, nil
}

// GetRingState returns metadata about the current hash ring state.
func (r *HashRing) GetRingState() RingState {
	r.mu.RLock()
	defer r.mu.RUnlock()

	distribution := make(map[string]int)
	for nodeID := range r.virtualNodeMap {
		distribution[nodeID] = len(r.virtualNodeMap[nodeID])
	}

	return RingState{
		NodeCount:       len(r.virtualNodeMap),
		VirtualNodeCount: len(r.virtualNodes),
		Distribution:    distribution,
		Variance:        0.0, // TODO: Calculate variance
	}
}

