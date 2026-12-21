set shell := ["bash", "-euo", "pipefail", "-c"]

binary := "slackfmt-go"
prefix := env_var_or_default("PREFIX", env_var("HOME") + "/.local/bin")

[private]
default:
    @just --list --unsorted

# Format all Go code
[group('quality')]
fmt:
    golangci-lint fmt ./...

# Check formatting without modifying (CI-safe)
[group('quality')]
fmt-check:
    golangci-lint fmt --diff ./...

# Fail on real Slack ids, org names or ticket refs (this repo is public)
[group('quality')]
private-data:
    ./scripts/check-private-data.sh

# Scan the full history for committed credentials
[group('quality')]
secrets:
    betterleaks git --no-banner --redact --validate=false --analyze=false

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

# Report known vulnerabilities in dependencies
[group('quality')]
vuln:
    go run golang.org/x/vuln/cmd/govulncheck@latest ./...

# Install git hooks (format + lint + leak checks on commit, tests on push)
[group('deps')]
hooks:
    # Must be a real binary, not `go run`: the generated hook shells out to
    # `lefthook` and, when it is not on PATH, prints a notice and lets the
    # commit through - a silently disabled hook.
    @command -v lefthook >/dev/null || { echo "lefthook not on PATH - brew install lefthook"; exit 1; }
    lefthook install

# Tidy and verify modules
[group('deps')]
tidy:
    go mod tidy
    go mod verify

# Full gate: format check + lint + test
[group('ci')]
check: private-data secrets fmt-check lint test
    @echo "All checks passed"

# Remove build artifacts
[group('ci')]
clean:
    go clean
    rm -f {{ binary }} coverage.out
