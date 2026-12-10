BINARY := aiq
INSTALL_DIR ?= $(HOME)/.local/bin
SHARE_DIR ?= $(HOME)/.local/share/aiq

.PHONY: all build test consent install menubar daemon-install clean

all: build

build:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o $(BINARY) ./cmd/aiq

test:
	CGO_ENABLED=0 go test -v ./...

consent:
	@case "$$(printf '%s' "$${AIQ_PING_CONSENT:-}" | tr '[:upper:]' '[:lower:]')" in \
		1|y|yes|true) exit 0 ;; \
		0|n|no|false) echo "Ping test consent declined. Nothing was installed or executed."; exit 1 ;; \
	esac; \
	printf "aiq runs a very short ping test (1-word 'OK' probe) to verify models exist and are usable.\nIf you do not agree, nothing will be installed or executed.\nDo you agree to allow very short ping tests? [y/N]: "; \
	read ans || ans=""; \
	case "$$(printf '%s' "$$ans" | tr '[:upper:]' '[:lower:]')" in \
		y|yes) ;; \
		*) echo "Ping test consent not granted. Nothing was installed or executed."; exit 1 ;; \
	esac

install: consent
	$(MAKE) build
	@mkdir -p "$(INSTALL_DIR)"
	install -m 0755 $(BINARY) "$(INSTALL_DIR)/$(BINARY)"
	@"$(INSTALL_DIR)/$(BINARY)" consent grant >/dev/null
	@if [ "$$(uname -s)" = "Darwin" ]; then \
		mkdir -p "$(SHARE_DIR)/apps"; \
		rm -rf "$(SHARE_DIR)/apps/macos-menubar"; \
		cp -R apps/macos-menubar "$(SHARE_DIR)/apps/macos-menubar"; \
	fi
	@echo "Installed $(BINARY) to $(INSTALL_DIR)/$(BINARY)"

menubar: consent
	$(MAKE) build
	@./$(BINARY) consent grant >/dev/null
	./$(BINARY) menubar start

daemon-install: consent
	$(MAKE) build
	@./$(BINARY) consent grant >/dev/null
	./$(BINARY) daemon install --interval 5m

clean:
	rm -f $(BINARY)
	rm -rf dist apps/macos-menubar/build
