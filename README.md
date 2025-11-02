# FlashCache

A distributed key-value cache built in Go. Think of it like Redis, but built from scratch to understand how distributed systems actually work.

## What I'm Building

I'm implementing a distributed cache that can scale across multiple nodes without a central coordinator. The goal is to learn how systems like Redis, Memcached, and DynamoDB handle data distribution, node failures, and consistent hashing.

### Planned Features

- ✅ **Consistent Hashing** - Distribute keys evenly across nodes
- ⏳ **LRU Eviction** - Automatically free up memory when needed
- ⏳ **gRPC API** - Fast, type-safe cache operations
- ⏳ **Service Discovery** - Nodes automatically find each other
- ⏳ **TTL Expiration** - Keys expire automatically
- ⏳ **Observability** - Metrics and dashboards

## Current Status

**What's Working:**
- Consistent hashing algorithm with virtual nodes
- Keys are distributed across nodes using xxHash
- Automatic rebalancing when nodes join/leave
- All core functionality tested and working

**Performance:**
- Hash computation: ~12ns per key
- Ring lookup: ~29ns (O(log n) binary search)
- Test coverage: 98.4%

## Getting Started

You'll need Go 1.21+ installed.

```bash
# Download dependencies
go mod download

# Run tests
go test ./...

# Run with race detector (checks for thread safety issues)
go test -race ./...

# See test coverage
go test -cover ./...
```

## Project Structure

```
distributed_cache/
├── internal/
│   └── hashing/          # Consistent hashing (implemented)
│       ├── hash.go       # Hash functions
│       ├── ring.go       # Hash ring implementation
│       └── *_test.go     # Tests
├── pkg/
│   └── cache/            # Will hold cache storage
├── go.mod
└── README.md
```

## What's Next

Working on the in-memory cache storage with LRU eviction next. After that, I'll add the gRPC API so you can actually use this thing.

## Why I'm Building This

I wanted to understand distributed systems at a deeper level. Reading papers is one thing, but actually implementing consistent hashing, handling node failures, and building a working system teaches you way more. This is a learning project, not meant for production use (though the code is solid).

## License

MIT
