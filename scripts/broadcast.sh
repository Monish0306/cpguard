#!/bin/sh
# Naive push: write one config to every region at once, with no checks.
set -eu
[ -f "$1" ] || { echo "no such file: $1" >&2; exit 1; }
for r in canary region-b region-c; do
	mkdir -p "deploy/run/$r"
	cp "$1" "deploy/run/$r/config.tmp"
	mv "deploy/run/$r/config.tmp" "deploy/run/$r/config.json"
done
echo "pushed $1 to all regions"
