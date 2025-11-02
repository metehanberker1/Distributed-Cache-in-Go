.PHONY: test test-race bench lint fmt vet clean

# Run all tests
test:
	go test -v -coverprofile=coverage.out ./...

# Run tests with race detector
test-race:
	go test -race -v ./...

# Run benchmarks
bench:
	go test -bench=. -benchmem ./...

# Run linter (if golangci-lint is installed)
lint:
	golangci-lint run

# Format code
fmt:
	go fmt ./...

# Run go vet
vet:
	go vet ./...

# Clean build artifacts
clean:
	go clean -cache
	rm -f coverage.out

# Install dependencies
deps:
	go mod download
	go mod tidy

# Coverage report
coverage: test
	go tool cover -html=coverage.out -o coverage.html

