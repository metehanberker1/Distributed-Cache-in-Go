package hashing

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHashKey(t *testing.T) {
	tests := []struct {
		name     string
		key      string
		wantHash uint64
	}{
		{
			name:     "empty key",
			key:      "",
			wantHash: 0, // xxHash of empty string
		},
		{
			name:     "simple key",
			key:      "user:123",
			wantHash: 0, // Will be computed
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hash := HashKey(tt.key)
			require.NotZero(t, hash, "hash should not be zero for non-empty key")
			
			// Hash should be deterministic
			hash2 := HashKey(tt.key)
			assert.Equal(t, hash, hash2, "hash should be deterministic")
		})
	}
}

func TestHashKey_Deterministic(t *testing.T) {
	key := "test-key-12345"
	hash1 := HashKey(key)
	hash2 := HashKey(key)
	assert.Equal(t, hash1, hash2, "same key should produce same hash")
}

func TestHashKey_DifferentKeys(t *testing.T) {
	hash1 := HashKey("key1")
	hash2 := HashKey("key2")
	assert.NotEqual(t, hash1, hash2, "different keys should produce different hashes")
}

func TestHashNode(t *testing.T) {
	nodeID := "node-1"
	index := 0
	
	hash1 := HashNode(nodeID, index)
	hash2 := HashNode(nodeID, index)
	
	assert.Equal(t, hash1, hash2, "same node and index should produce same hash")
	
	// Different indices should produce different hashes
	hash3 := HashNode(nodeID, 1)
	assert.NotEqual(t, hash1, hash3, "different virtual node indices should produce different hashes")
	
	// Different nodes should produce different hashes
	hash4 := HashNode("node-2", index)
	assert.NotEqual(t, hash1, hash4, "different node IDs should produce different hashes")
}

func BenchmarkHashKey(b *testing.B) {
	key := "user:12345:cache-key-with-some-length"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		HashKey(key)
	}
}

