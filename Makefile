.PHONY: proto-gen build run-server run-agent clean

proto-gen:
	protoc \
		--go_out=. --go_opt=paths=source_relative \
		--go-grpc_out=. --go-grpc_opt=paths=source_relative \
		proto/dcm/v1/dcm.proto
	mv proto/dcm/v1/*.go gen/dcm/v1/

build:
	go build -o bin/dcm-server ./cmd/dcm-server
	go build -o bin/dcm-agent ./cmd/dcm-agent

run-server:
	go run ./cmd/dcm-server --grpc-addr=:9000 --http-addr=:8080

run-agent:
	go run ./cmd/dcm-agent --server=localhost:9000 --environment=staging --service-types=vm,container

clean:
	rm -rf bin/
