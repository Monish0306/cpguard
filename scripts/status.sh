#!/bin/sh
# Compare what the parent health check says with what a real request gets.
printf '%-10s %-22s %s\n' REGION "PARENT HEALTH" "REAL REQUEST"
i=1
for r in canary region-b region-c; do
	parent=$(curl -s -m 2 "localhost:909$i/healthz" || true)
	code=$(curl -s -m 2 -o /dev/null -w '%{http_code}' -H 'Host: shop.test' "localhost:808$i/" || true)
	printf '%-10s %-22s %s\n' "$r" "${parent:-unreachable}" "$code"
	i=$((i + 1))
done
