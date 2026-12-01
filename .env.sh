# Source this to use the project-local Go toolchain if Go is not on PATH.
if ! command -v go >/dev/null 2>&1 && [ -x "$PWD/.toolchain/go/bin/go" ]; then
  export PATH="$PWD/.toolchain/go/bin:$PATH"
  export GOPATH="$PWD/.toolchain/gopath" GOMODCACHE="$PWD/.toolchain/gopath/pkg/mod" GOCACHE="$PWD/.toolchain/cache"
fi
