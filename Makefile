IMAGE ?= ghcr.io/mfamador/vache
VERSION ?= dev

.PHONY: run test integration sidecar lint docker

run:
	go run ./cmd/vache

test:
	go test -race ./...

integration:
	docker run -d --rm --name vache-test-redis -p 127.0.0.1::6379 redis:8-alpine
	REDIS_ADDR=$$(docker port vache-test-redis 6379) go test -race -tags integration ./test; \
		code=$$?; docker stop vache-test-redis; exit $$code

sidecar: docker
	test/sidecar.sh

lint:
	golangci-lint run

docker:
	docker build -f build/Dockerfile -t $(IMAGE):$(VERSION) .
	docker build -f build/init/Dockerfile -t $(IMAGE)-init:$(VERSION) .
