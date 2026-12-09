BINARY := aiq
INSTALL_DIR ?= $(HOME)/.local/bin
SHARE_DIR ?= $(HOME)/.local/share/aiq

.PHONY: all build test install menubar daemon-install clean

all: build

build:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o $(BINARY) ./cmd/aiq

test:
	CGO_ENABLED=0 go test -v ./...

install: build
	@mkdir -p "$(INSTALL_DIR)"
	install -m 0755 $(BINARY) "$(INSTALL_DIR)/$(BINARY)"
	@if [ "$$(uname -s)" = "Darwin" ]; then \
		mkdir -p "$(SHARE_DIR)/apps"; \
		rm -rf "$(SHARE_DIR)/apps/macos-menubar"; \
		cp -R apps/macos-menubar "$(SHARE_DIR)/apps/macos-menubar"; \
	fi
	@echo "Installed $(BINARY) to $(INSTALL_DIR)/$(BINARY)"

menubar: build
	./$(BINARY) menubar start

daemon-install: build
	./$(BINARY) daemon install --interval 5m

clean:
	rm -f $(BINARY)
	rm -rf dist apps/macos-menubar/build
