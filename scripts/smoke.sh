#!/bin/sh
# Talks MCP to a server command over standard input and output, without the
# network: handshake, tool list, and one call that must be refused.
set -eu
out=$( {
  echo '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"smoke","version":"1"}}}'
  echo '{"jsonrpc":"2.0","method":"notifications/initialized"}'
  echo '{"jsonrpc":"2.0","id":2,"method":"tools/list"}'
  echo '{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"meteorite_get","arguments":{}}}'
  sleep 3
} | "$@")
for want in '"name":"nasa-meteorites-mcp"' meteorite_search meteorite_get meteorite_stats fireball_search asteroid_approaches impact_risk 'give either id or name'; do
  case $out in
    *"$want"*) echo "ok: $want" ;;
    *) echo "missing: $want" >&2; echo "$out" >&2; exit 1 ;;
  esac
done
