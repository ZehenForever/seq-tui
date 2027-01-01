# The terminal version of SpielEngine Quest. Under the GNU GPL, version 3 (LICENSE).
#
#   make build                      the program, ./seq-tui, for this computer
#   make test                       vet and the tests
#   make release VERSION=v0.1.1    the four programs of the downloads, in dist/
#
# make release builds with Go 1.27.5 (GOTOOLCHAIN fetches it when another Go is
# installed), so each program is the same bytes as the seq-tui in the download
# of the same name.
.PHONY: build test release

VERSION ?= v0.1.1
GATEWAY := wss://seq.spielengine.com/seq/v1
GO_VERSION := go1.27.5
LDFLAGS := -s -w -X main.version=$(VERSION) -X main.gateway=$(GATEWAY)
TARGETS := darwin/arm64 darwin/amd64 linux/amd64 linux/arm64

build:
	go build -trimpath -buildvcs=false -ldflags '$(LDFLAGS)' -o seq-tui ./cmd/seq-tui

test:
	go vet ./...
	go test ./...

release:
	@for t in $(TARGETS); do \
		os=$${t%/*}; arch=$${t#*/}; out=dist/seq-tui-$(VERSION)-$$os-$$arch/seq-tui; \
		echo "$$out"; \
		GOTOOLCHAIN=$(GO_VERSION) GOFLAGS= GOAMD64=v1 GOARM64=v8.0 CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch \
			go build -trimpath -buildvcs=false -ldflags '$(LDFLAGS)' -o $$out ./cmd/seq-tui || exit 1; \
	done
