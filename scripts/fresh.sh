#!/usr/bin/env bash
# Starts Sparck as a first-time user would see it: empty config, empty index,
# straight to /welcome. State lives in .sparck/fresh/ (git-ignored) and is
# wiped on every run, so the real user config is never touched.
set -euo pipefail
cd "$(dirname "$0")/.."
rm -rf .sparck/fresh
exec go run -tags copilot_no_inprocess ./cmd/sparck -config .sparck/fresh/sparck.yaml serve "$@"
