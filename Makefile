REPO=marcoamador
NAME=vache
VERSION=1.1.4
INIT_VERSION=1.1.4

all: docker
clean: docker-clean

run:
	go run cmd/vache/main.go

build:
	go build -o /dev/null -ldflags "-s -w" ./cmd/vache

deps:
	go mod tidy

godog:
	cd test && godog

swag:
	swag init -g ./cmd/vache/main.go -o ./doc/swagger

docker:
	docker build -f build/Dockerfile -t $(REPO)/$(NAME):$(VERSION) .
	docker build -f build/init/Dockerfile -t $(REPO)/$(NAME)-init:$(INIT_VERSION) .

docker-push:
	docker push $(REPO)/$(NAME):$(VERSION)
	docker push $(REPO)/$(NAME)-init:$(INIT_VERSION)

docker-clean:
	docker rmi $(REPO)/$(NAME):$(VERSION)

docker-run:
	docker run -f build/Dockerfile --rm --name $(NAME) $(REPO)/$(NAME):$(VERSION)

docker-test:
	docker build -f build/Dockerfile --target tester .

lint:
	docker run --rm \
		-w /app \
		-v $(shell pwd):/app:ro \
		-v $(shell pwd)/.cache/go-build:/root/.cache/go-build:rw \
		-v $(shell pwd)/.cache/golangci-lint:/root/.cache/golangci-lint:rw \
		-v $(shell pwd)/.cache/go/pkg/mod:/root/go/pkg/mod:rw \
		golangci-lint

.PHONY: build run lint
