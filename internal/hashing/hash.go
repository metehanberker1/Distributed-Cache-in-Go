package hashing

import (
	"github.com/cespare/xxhash/v2"
)

// HashKey computes the hash of a key using xxHash algorithm.
// Returns a 64-bit hash value suitable for consistent hashing.
func HashKey(key string) uint64 {
	return xxhash.Sum64String(key)
}

// HashNode computes the hash for a virtual node.
// Virtual nodes are identified by "nodeID:virtualNodeIndex" format.
func HashNode(nodeID string, virtualNodeIndex int) uint64 {
	key := nodeID + ":" + string(rune(virtualNodeIndex))
	return xxhash.Sum64String(key)
}

