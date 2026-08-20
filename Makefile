VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
TARGETS := darwin_amd64 darwin_arm64 linux_amd64 linux_arm64

.PHONY: build vet test build-all clean

build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o aicmd .

vet:
	go vet ./...

test:
	go test ./...

build-all:
	@mkdir -p dist
	@for t in $(TARGETS); do \
		GOOS=$${t%_*} GOARCH=$${t#*_} \
		go build -trimpath -ldflags "$(LDFLAGS)" -o dist/aicmd_$$t . ; \
		echo "built dist/aicmd_$$t" ; \
	done

clean:
	rm -rf dist aicmd
