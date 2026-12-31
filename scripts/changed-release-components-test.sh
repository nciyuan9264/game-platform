#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SCRIPT="$ROOT/scripts/changed-release-components.sh"
files="$(mktemp)"
trap 'rm -f "$files"' EXIT

assert_case() {
  local expected="$1"
  shift
  printf '%s\n' "$@" >"$files"
  actual="$(
    CHANGED_FILES_FILE="$files" "$SCRIPT" base head |
      jq -cS .
  )"
  expected="$(jq -cS . <<<"$expected")"
  if [[ "$actual" != "$expected" ]]; then
    printf 'changed component mismatch\nexpected: %s\nactual:   %s\n' \
      "$expected" "$actual" >&2
    exit 1
  fi
}

assert_case \
  '{"center":[],"games":["acquire"],"productionChange":true,"docsOnly":false}' \
  internal/plugins/acquire/rules/step1.go \
  internal/plugins/acquire/rules/step1_test.go

assert_case \
  '{"center":[],"games":["acquire","azul","cantstop","carcassonne","cascadia","catan","davinci","forsale","fugitive","hex","hive","hunao","loveletter","onitama","othello","quoridor","sevenwonders","sixnimmt","splendor","tickettoride","warchest","yahtzee","yinsh"],"productionChange":true,"docsOnly":false}' \
  internal/roomhost/host.go

assert_case \
  '{"center":["platform-rpc"],"games":["acquire","azul","cantstop","carcassonne","cascadia","catan","davinci","forsale","fugitive","hex","hive","hunao","loveletter","onitama","othello","quoridor","sevenwonders","sixnimmt","splendor","tickettoride","warchest","yahtzee","yinsh"],"productionChange":true,"docsOnly":false}' \
  internal/history/replay_codec.go

assert_case \
  '{"center":[],"games":[],"productionChange":false,"docsOnly":true}' \
  README.md \
  docs/game-plugin-guide.md

assert_case \
  '{"center":["admin-rpc","control-plane","gateway","migrate-schema","platform-rpc"],"games":["acquire","azul","cantstop","carcassonne","cascadia","catan","davinci","forsale","fugitive","hex","hive","hunao","loveletter","onitama","othello","quoridor","sevenwonders","sixnimmt","splendor","tickettoride","warchest","yahtzee","yinsh"],"productionChange":true,"docsOnly":false}' \
  internal/contracts/types.go

assert_case \
  '{"center":["admin-rpc","control-plane","gateway","migrate-schema","platform-rpc"],"games":[],"productionChange":true,"docsOnly":false}' \
  docker-compose.center.prod.yml

assert_case \
  '{"center":[],"games":["acquire","azul","cantstop","carcassonne","cascadia","catan","davinci","forsale","fugitive","hex","hive","hunao","loveletter","onitama","othello","quoridor","sevenwonders","sixnimmt","splendor","tickettoride","warchest","yahtzee","yinsh"],"productionChange":true,"docsOnly":false}' \
  docker-compose.games.prod.yml

assert_case \
  '{"center":["admin-rpc","control-plane","gateway","migrate-schema","platform-rpc"],"games":["acquire","azul","cantstop","carcassonne","cascadia","catan","davinci","forsale","fugitive","hex","hive","hunao","loveletter","onitama","othello","quoridor","sevenwonders","sixnimmt","splendor","tickettoride","warchest","yahtzee","yinsh"],"productionChange":true,"docsOnly":false}' \
  .github/workflows/deploy.yml

assert_case \
  '{"center":[],"games":["yinsh"],"productionChange":true,"docsOnly":false}' \
  internal/plugins/yinsh/rules.go \
  internal/plugins/yinsh/rules_test.go

assert_case \
  '{"center":[],"games":["othello"],"productionChange":true,"docsOnly":false}' \
  internal/plugins/othello/rules.go \
  internal/plugins/othello/rules_test.go

assert_case \
  '{"center":[],"games":["fugitive"],"productionChange":true,"docsOnly":false}' \
  internal/plugins/fugitive/rules.go \
  internal/plugins/fugitive/rules_test.go

assert_case \
  '{"center":[],"games":["warchest"],"productionChange":true,"docsOnly":false}' \
  internal/plugins/warchest/rules.go \
  internal/plugins/warchest/rules_test.go

assert_case \
  '{"center":[],"games":["quoridor"],"productionChange":true,"docsOnly":false}' \
  internal/plugins/quoridor/rules.go \
  internal/plugins/quoridor/rules_test.go

assert_case \
  '{"center":[],"games":["hex"],"productionChange":true,"docsOnly":false}' \
  internal/plugins/hex/rules.go \
  internal/plugins/hex/rules_test.go

assert_case \
  '{"center":[],"games":["loveletter"],"productionChange":true,"docsOnly":false}' \
  internal/plugins/loveletter/rules.go \
  internal/plugins/loveletter/rules_test.go

assert_case \
  '{"center":[],"games":["sixnimmt"],"productionChange":true,"docsOnly":false}' \
  internal/plugins/sixnimmt/rules.go \
  internal/plugins/sixnimmt/rules_test.go

assert_case \
  '{"center":[],"games":["forsale"],"productionChange":true,"docsOnly":false}' \
  internal/plugins/forsale/rules.go \
  internal/plugins/forsale/rules_test.go

assert_case \
  '{"center":[],"games":["onitama"],"productionChange":true,"docsOnly":false}' \
  internal/plugins/onitama/rules.go \
  internal/plugins/onitama/rules_test.go

assert_case \
  '{"center":[],"games":["hive"],"productionChange":true,"docsOnly":false}' \
  internal/plugins/hive/rules.go \
  internal/plugins/hive/rules_test.go

assert_case \
  '{"center":[],"games":["cantstop"],"productionChange":true,"docsOnly":false}' \
  internal/plugins/cantstop/rules.go \
  internal/plugins/cantstop/rules_test.go

assert_case \
  '{"center":["admin-rpc"],"games":[],"productionChange":true,"docsOnly":false}' \
  internal/adminanalytics/overview.go \
  internal/adminrpc/handler.go \
  cmd/admin-rpc/main.go

printf 'changed release component tests passed\n'

assert_case '{"center":[],"games":["azul"],"productionChange":true,"docsOnly":false}' internal/plugins/azul/rules.go internal/plugins/azul/rules_test.go

assert_case '{"center":[],"games":["catan"],"productionChange":true,"docsOnly":false}' internal/plugins/catan/rules.go cmd/roomhost-catan/main.go

assert_case '{"center":[],"games":["tickettoride"],"productionChange":true,"docsOnly":false}' internal/plugins/tickettoride/rules.go cmd/roomhost-tickettoride/main.go

assert_case '{"center":[],"games":["sevenwonders"],"productionChange":true,"docsOnly":false}' internal/plugins/sevenwonders/rules.go cmd/roomhost-sevenwonders/main.go

assert_case '{"center":[],"games":["yahtzee"],"productionChange":true,"docsOnly":false}' internal/plugins/yahtzee/rules.go cmd/roomhost-yahtzee/main.go

assert_case '{"center":[],"games":["carcassonne"],"productionChange":true,"docsOnly":false}' internal/plugins/carcassonne/rules.go cmd/roomhost-carcassonne/main.go

assert_case '{"center":[],"games":["cascadia"],"productionChange":true,"docsOnly":false}' internal/plugins/cascadia/rules.go cmd/roomhost-cascadia/main.go
