BINARY := gtarot-web
IMAGE := registry.starnix.net/library/gtarot-web
TAG := $(shell git rev-parse --short HEAD)

.PHONY: build test docker push clean

build:
	CGO_ENABLED=0 go build -o $(BINARY) .

test:
	go vet ./...
	go test -race ./...

docker:
	docker build -t $(IMAGE):$(TAG) -t $(IMAGE):latest .

push: docker
	docker push $(IMAGE):$(TAG)
	docker push $(IMAGE):latest

clean:
	rm -f $(BINARY)
