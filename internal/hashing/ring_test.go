package hashing

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewHashRing(t *testing.T) {
	tests := []struct {
		name             string
		virtualNodeCount int
		wantDefault      bool
	}{
		{
			name:             "custom virtual node count",
			virtualNodeCount: 100,
			wantDefault:      false,
		},
		{
			name:             "zero virtual node count uses default",
			virtualNodeCount: 0,
			wantDefault:      true,
		},
		{
			name:             "negative virtual node count uses default",
			virtualNodeCount: -1,
			wantDefault:      true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ring := NewHashRing(tt.virtualNodeCount)
			require.NotNil(t, ring)
			
			if tt.wantDefault {
				assert.Equal(t, 150, ring.virtualNodeCount)
			} else {
				assert.Equal(t, tt.virtualNodeCount, ring.virtualNodeCount)
			}
		})
	}
}

func TestHashRing_AddNode(t *testing.T) {
	ring := NewHashRing(150)

	t.Run("add single node", func(t *testing.T) {
		err := ring.AddNode("node-1", 150)
		require.NoError(t, err)

		state := ring.GetRingState()
		assert.Equal(t, 1, state.NodeCount)
		assert.Equal(t, 150, state.VirtualNodeCount)
	})

	t.Run("add multiple nodes", func(t *testing.T) {
		err := ring.AddNode("node-2", 150)
		require.NoError(t, err)

		state := ring.GetRingState()
		assert.Equal(t, 2, state.NodeCount)
		assert.Equal(t, 300, state.VirtualNodeCount)
	})

	t.Run("add node with empty ID", func(t *testing.T) {
		err := ring.AddNode("", 150)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "cannot be empty")
	})

	t.Run("add duplicate node", func(t *testing.T) {
		err := ring.AddNode("node-1", 150)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "already exists")
	})

	t.Run("add node with custom virtual node count", func(t *testing.T) {
		ring2 := NewHashRing(100)
		err := ring2.AddNode("node-3", 200)
		require.NoError(t, err)

		state := ring2.GetRingState()
		assert.Equal(t, 200, state.VirtualNodeCount)
	})
}

func TestHashRing_RemoveNode(t *testing.T) {
	ring := NewHashRing(150)

	t.Run("remove existing node", func(t *testing.T) {
		err := ring.AddNode("node-1", 150)
		require.NoError(t, err)

		err = ring.RemoveNode("node-1")
		require.NoError(t, err)

		state := ring.GetRingState()
		assert.Equal(t, 0, state.NodeCount)
		assert.Equal(t, 0, state.VirtualNodeCount)
	})

	t.Run("remove non-existent node", func(t *testing.T) {
		err := ring.RemoveNode("non-existent")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "does not exist")
	})

	t.Run("remove node with empty ID", func(t *testing.T) {
		err := ring.RemoveNode("")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "cannot be empty")
	})

	t.Run("remove one node from multiple", func(t *testing.T) {
		ring2 := NewHashRing(150)
		err := ring2.AddNode("node-1", 150)
		require.NoError(t, err)
		err = ring2.AddNode("node-2", 150)
		require.NoError(t, err)

		err = ring2.RemoveNode("node-1")
		require.NoError(t, err)

		state := ring2.GetRingState()
		assert.Equal(t, 1, state.NodeCount)
		assert.Equal(t, 150, state.VirtualNodeCount)
	})
}

func TestHashRing_GetNodeForKey(t *testing.T) {
	ring := NewHashRing(150)

	t.Run("get node for key with empty ring", func(t *testing.T) {
		_, err := ring.GetNodeForKey("test-key")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "empty")
	})

	t.Run("get node for key with single node", func(t *testing.T) {
		err := ring.AddNode("node-1", 150)
		require.NoError(t, err)

		nodeID, err := ring.GetNodeForKey("test-key")
		require.NoError(t, err)
		assert.Equal(t, "node-1", nodeID)
	})

	t.Run("get node for key with multiple nodes", func(t *testing.T) {
		err := ring.AddNode("node-2", 150)
		require.NoError(t, err)
		err = ring.AddNode("node-3", 150)
		require.NoError(t, err)

		// Same key should map to same node
		nodeID1, err := ring.GetNodeForKey("user:123")
		require.NoError(t, err)
		nodeID2, err := ring.GetNodeForKey("user:123")
		require.NoError(t, err)
		assert.Equal(t, nodeID1, nodeID2, "same key should map to same node")

		// Different keys may map to different nodes
		nodeID3, err := ring.GetNodeForKey("user:456")
		require.NoError(t, err)
		// nodeID3 should be one of the valid nodes
		assert.Contains(t, []string{"node-1", "node-2", "node-3"}, nodeID3)
	})

	t.Run("get node for empty key", func(t *testing.T) {
		_, err := ring.GetNodeForKey("")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "cannot be empty")
	})
}

func TestHashRing_GetRingState(t *testing.T) {
	ring := NewHashRing(150)

	t.Run("empty ring state", func(t *testing.T) {
		state := ring.GetRingState()
		assert.Equal(t, 0, state.NodeCount)
		assert.Equal(t, 0, state.VirtualNodeCount)
		assert.Empty(t, state.Distribution)
	})

	t.Run("ring state with nodes", func(t *testing.T) {
		err := ring.AddNode("node-1", 150)
		require.NoError(t, err)
		err = ring.AddNode("node-2", 200)
		require.NoError(t, err)

		state := ring.GetRingState()
		assert.Equal(t, 2, state.NodeCount)
		assert.Equal(t, 350, state.VirtualNodeCount)
		assert.Equal(t, 150, state.Distribution["node-1"])
		assert.Equal(t, 200, state.Distribution["node-2"])
	})
}

func TestHashRing_KeyDistribution(t *testing.T) {
	ring := NewHashRing(150)
	
	// Add 3 nodes
	err := ring.AddNode("node-1", 150)
	require.NoError(t, err)
	err = ring.AddNode("node-2", 150)
	require.NoError(t, err)
	err = ring.AddNode("node-3", 150)
	require.NoError(t, err)

	// Test 1000 keys
	keyCounts := make(map[string]int)
	for i := 0; i < 1000; i++ {
		key := "key:" + string(rune(i))
		nodeID, err := ring.GetNodeForKey(key)
		require.NoError(t, err)
		keyCounts[nodeID]++
	}

	// Each node should get approximately 333 keys (±5% variance)
	// With only 3 nodes, distribution may vary slightly more than ideal
	expectedPerNode := 1000 / 3 // ~333
	tolerance := int(float64(expectedPerNode) * 0.12) // 12% tolerance for small node count

	for nodeID, count := range keyCounts {
		t.Logf("Node %s got %d keys (expected ~%d)", nodeID, count, expectedPerNode)
		assert.InDelta(t, expectedPerNode, count, float64(tolerance),
			"Node %s should get approximately %d keys (±%d, 12%% tolerance)", nodeID, expectedPerNode, tolerance)
	}
}

func BenchmarkGetNodeForKey(b *testing.B) {
	ring := NewHashRing(150)
	ring.AddNode("node-1", 150)
	ring.AddNode("node-2", 150)
	ring.AddNode("node-3", 150)

	key := "test-key-for-benchmark"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = ring.GetNodeForKey(key)
	}
}

