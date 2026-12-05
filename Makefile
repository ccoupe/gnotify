# Go
BINARY  := gnotify
BIN_DIR := bin
PKG     := .

# Config
CONFIG  ?= config.example.toml

# Go build flags
GOFLAGS ?=
LDFLAGS ?= -ldflags "-s -w"
# The desktop build links the go-gui backend, which is only available under the
# gogui build tag. Override with GUI_TAGS= (empty) for a headless/no-window
# binary (see the nogui target).
GUI_TAGS ?= gogui

# Targets
LINUX_TARGETS := build-linux-amd64 build-linux-arm64
.PHONY: build build-linux $(LINUX_TARGETS) build-nogui run run-nogui test clean install lint vet tidy help

## build: compile the gnotify binary with the go-gui display backend
build:
	@mkdir -p $(BIN_DIR)
	go build -tags $(GUI_TAGS) $(GOFLAGS) $(LDFLAGS) -o $(BIN_DIR)/$(BINARY) $(PKG)

## build-linux: cross-compile both Linux go-gui binaries
build-linux: $(LINUX_TARGETS)

## build-linux-amd64: cross-compile the Linux x86_64 go-gui binary
## build-linux-arm64: cross-compile the Linux aarch64 go-gui binary
$(LINUX_TARGETS): build-linux-%:
	@mkdir -p "$(BIN_DIR)"
	GOOS=linux GOARCH=$* CGO_ENABLED=0 go build -tags gogui $(GOFLAGS) $(LDFLAGS) -o "$(BIN_DIR)/$(BINARY)-linux-$*" $(PKG)

## build-nogui: compile a headless binary (console backend, no go-gui window)
build-nogui:
	@mkdir -p $(BIN_DIR)
	go build $(GOFLAGS) $(LDFLAGS) -o $(BIN_DIR)/$(BINARY) $(PKG)

## run: build and run with the default config
run: build
	$(BIN_DIR)/$(BINARY) -c $(CONFIG)

## run-nogui: build and run a headless binary with the default config
run-nogui: build-nogui
	$(BIN_DIR)/$(BINARY) -c $(CONFIG)

## test: run unit tests
test:
	go test ./...

## lint: run go vet
lint vet:
	go vet ./...

## tidy: tidy go.mod/go.sum
tidy:
	go mod tidy

## install: install binary to /usr/local/bin
install: build
	install -m 755 $(BIN_DIR)/$(BINARY) /usr/local/bin/$(BINARY)

## clean: remove build artifacts
clean:
	rm -rf $(BIN_DIR)

## help: list available targets
help:
	@grep -E '^## ' Makefile | sed 's/## /  /'
