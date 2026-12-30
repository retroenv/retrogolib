GOLANGCI_VERSION = v2.16.0
RETROGOLINT_VERSION = v1.1.1
TEST_TIMEOUT ?= 60s
# golangci-lint checks only the files of one operating system in each run.
LINT_PLATFORMS ?= linux windows darwin

help: ## show help, shown by default if no target is specified
	@grep -E '^[0-9a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-30s\033[0m %s\n", $$1, $$2}'

lint: ## run code linters
	@for os in $(LINT_PLATFORMS); do \
		echo "golangci-lint: $$os"; \
		GOOS=$$os CGO_ENABLED=0 golangci-lint run ./... || exit 1; \
	done
	retrogolint

build: ## build code
	CGO_ENABLED=0 go build ./...

test: ## run tests
	go test -short -timeout $(TEST_TIMEOUT) -race ./...

build-platforms: ## cross-build supported desktop platforms without CGO
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build ./...
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./...
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build ./...
	GOOS=freebsd GOARCH=amd64 CGO_ENABLED=0 go build -gcflags="github.com/ebitengine/purego/internal/fakecgo=-std" ./...

test-integration: ## run long-running integration tests (SingleStepTests, Dormann, ZEXDOC, ZEXALL)
	go test -v -run 'TestSingleStep|TestDormann' -timeout 0 -race ./arch/cpu/cpu6502/
	go test -v -run 'TestSingleStep|TestZexdoc|TestZexall' -timeout 0 -race ./arch/cpu/z80/

test-sdl: ## run SDL2 and SDL3 backend tests against the installed shared libraries with dummy drivers
	go test -race -tags sdlintegration -timeout $(TEST_TIMEOUT) ./host/audio/sdl2 ./host/audio/sdl3 ./host/gui/sdl2 ./host/gui/sdl3

test-coverage: ## run unit tests and create test coverage
	go test -short -timeout $(TEST_TIMEOUT) ./... -coverprofile coverage.txt

test-coverage-web: test-coverage ## run unit tests and show test coverage in browser
	go tool cover -func coverage.txt | grep total | awk '{print "Total coverage: "$$3}'
	go tool cover -html=coverage.txt

install-linters: ## install all used linters
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@${GOLANGCI_VERSION}
	go install github.com/retroenv/retrogolint/cmd/retrogolint@${RETROGOLINT_VERSION}
