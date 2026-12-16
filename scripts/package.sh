#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
mkdir -p dist
mkdir dist/.lock || { echo "Packaging already running" >&2; exit 1; }
trap 'rmdir dist/.lock' EXIT
go vet ./...
go test -race ./...
for os in linux darwin; do
  for arch in amd64 arm64; do
    CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags="-s -w" -o "dist/hooklens-$os-$arch" ./server
  done
done
(
  cd dist
  cp ../LICENSE LICENSE
  shasum -a 256 LICENSE hooklens-* > SHA256SUMS
  shasum -a 256 -c SHA256SUMS
)
