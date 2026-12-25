#!/usr/bin/env bash
# MoMA CI：契约 -> 种子 -> 脚本语法 -> 严格 gate（失败即非零，不吞错）。
set -Eeuo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

python3 scripts/contract.py check
bash scripts/seed-demo.sh --check

for f in scripts/*.sh; do bash -n "$f"; done
python3 -m py_compile scripts/contract.py scripts/gate_assert.py scripts/gate_static_server.py
node --check scripts/gate_browser.mjs

GOFLAGS=-buildvcs=false bash scripts/gate.sh
