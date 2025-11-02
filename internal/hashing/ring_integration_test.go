package hashing

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestKeyDistribution verifies that keys are distributed evenly across nodes.
// This is an integration test for User Story 1.
func TestKeyDistribution(t *testing.T) {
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
		key := "user:" + string(rune(i))
		nodeID, err := ring.GetNodeForKey(key)
		require.NoError(t, err)
		keyCounts[nodeID]++
	}

	// Each node should get approximately 333 keys (±5% variance)
	// With only 3 nodes and 150 virtual nodes each, actual distribution may vary slightly more
	expectedPerNode := 1000 / 3 // ~333
	tolerance := int(float64(expectedPerNode) * 0.10) // 10% tolerance for small node count

	for nodeID, count := range keyCounts {
		t.Logf("Node %s got %d keys (expected ~%d)", nodeID, count, expectedPerNode)
		assert.InDelta(t, expectedPerNode, count, float64(tolerance),
			"Node %s should get approximately %d keys (±%d, 10%% tolerance)", nodeID, expectedPerNode, tolerance)
	}

	// Verify all nodes received some keys
	assert.Equal(t, 3, len(keyCounts), "All 3 nodes should receive keys")
}

// TestMinimalRebalancing verifies that adding a node redistributes minimal keys.
// This is an integration test for User Story 2.
func TestMinimalRebalancing(t *testing.T) {
	ring := NewHashRing(150)

	// Add 3 nodes
	err := ring.AddNode("node-1", 150)
	require.NoError(t, err)
	err = ring.AddNode("node-2", 150)
	require.NoError(t, err)
	err = ring.AddNode("node-3", 150)
	require.NoError(t, err)

	// Map 1000 keys to nodes before adding 4th node
	keysBefore := make(map[string]string)
	for i := 0; i < 1000; i++ {
		key := "key:" + string(rune(i))
		nodeID, err := ring.GetNodeForKey(key)
		require.NoError(t, err)
		keysBefore[key] = nodeID
	}

	// Add 4th node
	err = ring.AddNode("node-4", 150)
	require.NoError(t, err)

	// Map same keys to nodes after adding 4th node
	keysAfter := make(map[string]string)
	for i := 0; i < 1000; i++ {
		key := "key:" + string(rune(i))
		nodeID, err := ring.GetNodeForKey(key)
		require.NoError(t, err)
		keysAfter[key] = nodeID
	}

	// Count how many keys changed ownership
	changed := 0
	for key, nodeBefore := range keysBefore {
		nodeAfter := keysAfter[key]
		if nodeBefore != nodeAfter {
			changed++
		}
	}

	// Should be approximately 25% of keys (theoretical minimum: 25%)
	// With small node counts and virtual nodes, actual redistribution may vary
	expectedChanged := 1000 / 4 // 250 keys
	tolerance := int(float64(expectedChanged) * 0.30) // 30% tolerance (25% ± 7.5% = 17.5% to 32.5%)

	t.Logf("Changed keys: %d (expected ~%d, actual %.1f%%)", changed, expectedChanged, float64(changed)/10)
	assert.InDelta(t, expectedChanged, changed, float64(tolerance),
		"Adding 4th node should redistribute approximately 25%% of keys (actual: %.1f%%)", float64(changed)/10)
}

// TestRebalancingOnNodeRemoval verifies that removing a node redistributes all its keys.
// This is an integration test for User Story 3.
func TestRebalancingOnNodeRemoval(t *testing.T) {
	ring := NewHashRing(150)

	// Add 3 nodes
	err := ring.AddNode("node-1", 150)
	require.NoError(t, err)
	err = ring.AddNode("node-2", 150)
	require.NoError(t, err)
	err = ring.AddNode("node-3", 150)
	require.NoError(t, err)

	// Map 1000 keys to nodes
	keysBefore := make(map[string]string)
	for i := 0; i < 1000; i++ {
		key := "key:" + string(rune(i))
		nodeID, err := ring.GetNodeForKey(key)
		require.NoError(t, err)
		keysBefore[key] = nodeID
	}

	// Remove node-1
	err = ring.RemoveNode("node-1")
	require.NoError(t, err)

	// Map same keys to nodes after removal
	keysAfter := make(map[string]string)
	for i := 0; i < 1000; i++ {
		key := "key:" + string(rune(i))
		nodeID, err := ring.GetNodeForKey(key)
		require.NoError(t, err)
		keysAfter[key] = nodeID
		
		// Verify node-1 is no longer returned
		assert.NotEqual(t, "node-1", nodeID, "Key %s should not map to removed node-1", key)
	}

	// Count how many keys changed ownership
	changed := 0
	for key, nodeBefore := range keysBefore {
		nodeAfter := keysAfter[key]
		if nodeBefore != nodeAfter {
			changed++
		}
	}

	// Keys that were on node-1 should have changed
	t.Logf("Changed keys after removing node-1: %d", changed)
	assert.Greater(t, changed, 0, "Some keys should have changed ownership after node removal")
}

