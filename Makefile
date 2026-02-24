BINARY := aisle9
DB     := db/aisle9.db

.PHONY: build test clean sqlc proto

build:
	go build -o $(BINARY) .

test:
	go test ./...

clean:
	rm -f $(BINARY)

sqlc:
	sqlc generate

proto:
	protoc --go_out=paths=source_relative:. --go-grpc_out=paths=source_relative:. internal/dashpb/dashboard.proto
