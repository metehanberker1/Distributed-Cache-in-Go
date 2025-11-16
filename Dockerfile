# syntax=docker/dockerfile:1

FROM golang:1.21 AS build
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/flashcache ./cmd/flashcache

FROM gcr.io/distroless/base-debian12:nonroot
WORKDIR /
COPY --from=build /out/flashcache /flashcache
USER nonroot:nonroot
EXPOSE 50051 8080 9090
ENTRYPOINT ["/flashcache"]
