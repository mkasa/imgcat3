VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS  = -s -w -X main.version=$(VERSION)
GOFLAGS  = -trimpath -ldflags="$(LDFLAGS)"

.PHONY: build test vet fmt release clean

build:
	CGO_ENABLED=0 go build $(GOFLAGS) -o imgcat3 .

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -l -w .

# Cross-compile static binaries for every supported platform.
release:
	@mkdir -p dist
	@for os in linux darwin; do \
	  for arch in amd64 arm64; do \
	    echo "building dist/imgcat3-$$os-$$arch"; \
	    CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build $(GOFLAGS) \
	      -o dist/imgcat3-$$os-$$arch . || exit 1; \
	  done; \
	done

clean:
	rm -rf imgcat3 dist
