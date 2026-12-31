.PHONY: build check install package

build:
	go build -o waraq ./cmd/waraq

check:
	desktop-file-validate waraq.desktop
	@files=$$(gofmt -l cmd internal) && { test -z "$$files" || { echo "$$files"; exit 1; }; }
	go vet ./...
	golangci-lint run ./...
	go test ./...
	go test -race ./...

# Install for this user only. Desktop launchers may have a different PATH.
install: build
	@set -eu; \
	case "$$HOME" in /*) ;; *) echo "HOME must be absolute" >&2; exit 1 ;; esac; \
	case "$${XDG_DATA_HOME:-}" in /*) data=$$XDG_DATA_HOME ;; *) data=$$HOME/.local/share ;; esac; \
	bin=$$HOME/.local/bin/waraq; \
	install -Dm755 waraq "$$bin"; \
	install -Dm644 cmd/waraq/assets/waraq.svg "$$data/icons/hicolor/scalable/apps/waraq.svg"; \
	install -Dm644 cmd/waraq/assets/waraq.png "$$data/icons/hicolor/256x256/apps/waraq.png"; \
	exec_path=$$(printf '%s' "$$bin" | sed 's/["`$$\\]/\\&/g; s/\\/\\\\/g; s/%/%%/g'); \
	desktop-file-install --dir="$$data/applications" --set-key=Exec --set-value="\"$$exec_path\"" waraq.desktop; \
	touch "$$data/icons/hicolor"

package: export VERSION ?= 0.0.0
package:
	bash packaging/build.sh
