BINARY := gtarot-web
IMAGE := astrognome/gtarot-web

.PHONY: build docker clean

build:
	CGO_ENABLED=0 go build -o $(BINARY) .

docker:
	docker build -t $(IMAGE) .

clean:
	rm -f $(BINARY)
