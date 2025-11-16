package hashring

import (
	"github.com/cespare/xxhash/v2"
)

func Hash64(s string) uint64 {
	return xxhash.Sum64String(s)
}
