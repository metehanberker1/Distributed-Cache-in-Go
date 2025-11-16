package hashring_test

import (
	"testing"

	"flashcache/internal/hashring"
)

func TestRingDistribution(t *testing.T) {
	ring := hashring.NewRing(150)
	ring.AddNode("n1")
	ring.AddNode("n2")
	ring.AddNode("n3")
	counts := map[string]int{"n1":0,"n2":0,"n3":0}
	for i := 0; i < 3000; i++ {
		n, ok := ring.GetNodeForKey(itoa(i))
		if !ok { t.Fatalf("no node for key") }
		counts[n]++
	}
	for n, c := range counts {
		if c < 700 || c > 1300 { t.Fatalf("node %s uneven: %d", n, c) }
	}
}

func TestRingRebalance(t *testing.T) {
	ring := hashring.NewRing(150)
	ring.AddNode("n1"); ring.AddNode("n2"); ring.AddNode("n3")
	owned := map[int]string{}
	for i := 0; i < 1000; i++ { n, _ := ring.GetNodeForKey(itoa(i)); owned[i] = n }
	ring.AddNode("n4")
	moved := 0
	for i := 0; i < 1000; i++ { n, _ := ring.GetNodeForKey(itoa(i)); if n != owned[i] { moved++ } }
	if moved < 150 || moved > 350 { t.Fatalf("unexpected moved fraction: %d/1000", moved) }
}

func itoa(n int) string { if n == 0 { return "0" }; neg := n < 0; if neg { n = -n }; b := []byte{}; for n > 0 { b = append([]byte{byte('0'+n%10)}, b...); n/=10 }; if neg { b = append([]byte{'-'}, b...) }; return string(b) }
