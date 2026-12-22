#!/bin/sh
# Comprobaciones de calidad del repo: las ejecutan el CI y el hook pre-push,
# para que lo que pasa en local sea lo mismo que pasa en GitHub.
set -eu

cd "$(git rev-parse --show-toplevel)"

echo "==> gofmt"
unformatted=$(gofmt -l .)
if [ -n "$unformatted" ]; then
	echo "These files are not gofmt-formatted (run: gofmt -w .):"
	echo "$unformatted"
	exit 1
fi

# The tag leaves out the native part of the Copilot SDK, as in the releases.
echo "==> go vet"
go vet -tags copilot_no_inprocess ./...

echo "==> go test -race"
go test -tags copilot_no_inprocess -race ./...
