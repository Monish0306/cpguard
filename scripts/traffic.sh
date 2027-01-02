#!/bin/sh

url=${1:-http://localhost:8081}

while :; do
	curl -s -m 1 -o /dev/null -H 'Host: shop.test' "$url/" 2>/dev/null || :
	curl -s -m 1 -o /dev/null -H 'Host: shop.test' "$url/api" 2>/dev/null || :
	curl -s -m 1 -o /dev/null -H 'Host: shop.test' -H 'X-Debug-Trace: 1' "$url/" 2>/dev/null || :
	sleep 0.5
done
