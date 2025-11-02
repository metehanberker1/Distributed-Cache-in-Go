# FlashCache Setup Instructions

## Set Up Project

```bash
# Download dependencies
go mod download

# Tidy dependencies
go mod tidy

# Verify project structure
go list ./...
```

## Running Tests

```bash
# Run all tests
go test ./...

# Run tests with verbose output
go test ./... -v

# Run tests with coverage
go test -coverprofile=coverage.out ./...
go tool cover -html=coverage.out

# Run tests with race detector
go test -race ./...

# Run benchmarks
go test -bench=. -benchmem ./...
```

## Development Tools (Optional)

### Using Make

If you have Make installed, you can use:
```bash
make test
make bench
make fmt
```

## Troubleshooting

### Module errors

If you see module-related errors:
```bash
# Set Go proxy (if needed)
go env -w GOPROXY=https://proxy.golang.org,direct

# Clear module cache
go clean -modcache
go mod download
```

## Project Status

✅ **Implemented**: Consistent Hashing foundation (User Story 1)
- Hash utilities with xxHash
- Hash ring implementation
- Unit and integration tests

🚧 **Next**: Complete remaining user stories for Consistent Hashing, then move to Cache Storage

