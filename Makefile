BINARY := try-go

# VERSION is the single source of truth for the version number. It lives in
# the VERSION file at the repository root and is stamped into the binary at
# link time, so `--version`, the help header and the release artifacts can
# never drift apart. Override on the command line to cut a release:
#   make build VERSION=1.2.3
VERSION ?= $(shell cat VERSION)
LDFLAGS := -s -w -X github.com/infrarium/try-go/internal/cli.version=$(VERSION)

.PHONY: version
version:
	@cat VERSION

.PHONY: help version build test vet fmt run dist clean demos

# `help` is the default so a bare `make` lists targets. Each non-comment
# line in this file under a top-level name is a target; pull the bodies
# out so they print as a quick reference.
help:  ## Show this help.
	@awk 'BEGIN {FS = ":.*##"; printf "Targets:\n"} \
		/^[a-zA-Z_-]+:.*?##/ { printf "  \033[36m%-12s\033[0m %s\n", $$1, $$2 }' \
		$(MAKEFILE_LIST)
	@echo
	@echo "Override VERSION on the command line to cut a release:"
	@echo "  make dist VERSION=1.2.3"

# Defaulting to `help` is what most users want when they run `make`
# without arguments. The .PHONY line above keeps make from trying to
# build a file called `help`.
.DEFAULT_GOAL := help

build:  ## Compile try-go into the current directory.
	CGO_ENABLED=0 go build -trimpath -ldflags="$(LDFLAGS)" -o $(BINARY) .

test:  ## Run the unit tests.
	go test ./...

vet:  ## Run go vet.
	go vet ./...

fmt:  ## Reformat Go sources in place.
	gofmt -l -w .

run: build  ## Build and run the binary.
	./$(BINARY)

dist:  ## Cross-compile release artifacts into dist/.
	CGO_ENABLED=0 GOOS=linux  GOARCH=amd64 go build -trimpath -ldflags="$(LDFLAGS)" -o dist/$(BINARY)-linux-amd64  .
	CGO_ENABLED=0 GOOS=linux  GOARCH=arm64 go build -trimpath -ldflags="$(LDFLAGS)" -o dist/$(BINARY)-linux-arm64  .
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -trimpath -ldflags="$(LDFLAGS)" -o dist/$(BINARY)-darwin-amd64 .
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags="$(LDFLAGS)" -o dist/$(BINARY)-darwin-arm64 .
	@ls -lh dist/

clean:  ## Remove build artefacts and dist/.
	rm -rf dist $(BINARY)

# Regenerate the demo tapes, then record them. Each tape stages its own
# scratch bucket under /tmp, so recording touches nothing real.
demos: build  ## Regenerate the demo tapes and record each as a GIF.
	python3 demos/gen.py
	@for tape in demos/*.tape; do \
		name=$$(basename $$tape .tape); \
		echo "recording $$name"; \
		demos/record.sh "$$name" || exit 1; \
	done
	@ls -lh demos/*.gif

# Deliberately no install target.
#
# Where the binary lives is a per-machine decision: /usr/bin for a
# system-wide install, ~/.local/bin for a per-user one, or a package
# manager. A make target that guesses is a make target that is sometimes
# wrong and always surprising. Build it, then put it wherever you want.
#
# `try-go init` prints the shell wrapper. It does not install anything,
# and neither does the Makefile.