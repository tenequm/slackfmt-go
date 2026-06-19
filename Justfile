set shell := ["bash", "-euo", "pipefail", "-c"]

binary := "slack-format"
prefix := env_var_or_default("PREFIX", env_var("HOME") + "/.local/bin")

[private]
default:
    @just --list --unsorted

# Format all Go code
[group('quality')]
fmt:
    golangci-lint fmt ./...

# Run linter
[group('quality')]
lint:
    golangci-lint run ./...

# Run linter with auto-fix
[group('quality')]
lint-fix:
    golangci-lint run --fix ./...

# Run all tests with race detection
[group('test')]
test *args="./...":
    gotestsum --format testname -- -race {{ args }}

# Build the binary (cgo required for AppKit pasteboard)
[group('build')]
build:
    CGO_ENABLED=1 go build -trimpath -ldflags="-s -w" -o {{ binary }} ./cmd/{{ binary }}

# Build and install to PREFIX (default ~/.local/bin)
[group('build')]
install: build
    mkdir -p {{ prefix }}
    install -m 0755 {{ binary }} {{ prefix }}/{{ binary }}
    @echo "installed {{ prefix }}/{{ binary }}"

# Tidy and verify modules
[group('deps')]
tidy:
    go mod tidy
    go mod verify

# Full gate: lint + test
[group('ci')]
check: lint test
    @echo "All checks passed"

# Remove build artifacts
[group('ci')]
clean:
    go clean
    rm -f {{ binary }} coverage.out
