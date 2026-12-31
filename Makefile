ROOT_DIR := $(CURDIR)
BUILD_DIR := $(ROOT_DIR)/bin
PACKAGE := ./cmd/heroesinfinite-downloader
BINARY := heroesinfinite-downloader
DISTRIBUTION_DIR := $(ROOT_DIR)/distribution
VERSION := 0.1.0
VERSION_LABEL := RELEASE
VERSION_NAME :=
# Released platforms, as <GOOS>_<GOARCH>
PLATFORMS := linux_amd64 linux_arm64 windows_amd64 darwin_amd64 darwin_arm64
CGO_ENABLED=CGO_ENABLED=0
LDFLAGS := -trimpath -ldflags "-s -w -X github.com/SR-G/sul.BuildVersion=$(VERSION) -X github.com/SR-G/sul.BuildVersionLabel=$(VERSION_LABEL) -X github.com/SR-G/sul.BuildVersionName=$(VERSION_NAME)"

.PHONY: all build clean distribution format generate get-version help lint mod race run test

all: test build

build: ## Build the CLI binary
	mkdir -p $(BUILD_DIR)
	${CGO_ENABLED} go build $(LDFLAGS) -o $(BUILD_DIR)/$(BINARY) $(PACKAGE)

clean: ## Remove generated binaries
	rm -rf $(BUILD_DIR) ${DISTRIBUTION_DIR} >/dev/null 2>&1

distribution: clean ## [RELEASE] Build the release binaries for all platforms in distribution/
	mkdir -p $(DISTRIBUTION_DIR)
	@set -e; for platform in $(PLATFORMS); do \
		os=$${platform%_*}; arch=$${platform#*_}; name=$$os; ext=; \
		case $$os in \
			windows) ext=.exe ;; \
			darwin) name=macos ;; \
		esac; \
		echo "Building $$platform"; \
		$(CGO_ENABLED) GOOS=$$os GOARCH=$$arch go build $(LDFLAGS) -o $(DISTRIBUTION_DIR)/$(BINARY)-$$name-$$arch$$ext $(PACKAGE); \
	done

format: ## Format Go source files
	gofmt -w $$(find . -type f -name '*.go')

generate: ## Generate configuration documentation from argweave tags
	go generate ./...

get-version: ## Display the current version, as expected for the release tag
	@echo "v$(VERSION)-$(VERSION_LABEL)"

# Same compilation settings as distribution, so that both share the Go build cache
lint: ## Run go vet for every supported system
	@set -e; for os in linux windows darwin; do echo "go vet ($$os)"; $(CGO_ENABLED) GOOS=$$os go vet -trimpath ./...; done

mod: ## Tidy Go dependencies
	go mod tidy

run: ## Run the CLI with ARGS, for example make run ARGS='--list'
	go run $(PACKAGE) $(ARGS)

race: ## Run all tests with the race detector
	go test -race ./...

test: ## Run all tests
	go test ./...

help:    ## [HELP] Display commands defined in this makefile
	@sed \
		-e '/^[a-zA-Z0-9_\-]*:.*##/!d' \
		-e 's/:.*##\s*/:/' \
		-e 's/^\(.\+\):\(.*\)/$(shell tput setaf 6)\1$(shell tput sgr0):\2/' \
		$(MAKEFILE_LIST) | sort | column -c2 -t -s :