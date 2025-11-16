SHELL := /usr/bin/sh
.PHONY: proto tidy

PROTOC ?= protoc
PROTO_DIR=api/proto
OUT_DIR_INTERNAL=internal/grpcserver/pb

proto:
	mkdir -p $(OUT_DIR_INTERNAL)
	$(PROTOC) \
		-I $(PROTO_DIR) \
		--go_out=$(OUT_DIR_INTERNAL) --go_opt=paths=source_relative \
		--go-grpc_out=$(OUT_DIR_INTERNAL) --go-grpc_opt=paths=source_relative \
		$(PROTO_DIR)/flashcache.proto

 tidy:
	go mod tidy
