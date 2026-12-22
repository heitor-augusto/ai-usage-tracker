#!/usr/bin/env bash
set -euo pipefail

API_URL="${API_URL:-http://localhost:4200/api}"
API_URL="${API_URL%/}"
developer_id=dev-compose-e2e
developer_url="$API_URL/developers/$developer_id"
id_prefix=eca43f7a-a03a-4f24-8c9d-08bb8d4292

fail() {
  printf 'ERRO: %s\n' "$*" >&2
  exit 1
}

post() {
  local event_id="$id_prefix$1" response status
  response=$(curl -sS --max-time 15 -w $'\n%{http_code}' "$API_URL/events" \
    -H 'Content-Type: application/json' -d "{
      \"event_id\": \"$event_id\", \"developer_id\": \"$developer_id\", \"tool\": \"$2\",
      \"quantity\": $3, \"cost_usd\": $4, \"timestamp\": \"$5\"
    }") || fail "falha na gravação de $event_id"
  status=${response##*$'\n'}
  [[ $status == 201 || $status == 409 ]] ||
    fail "evento $event_id: esperava HTTP 201 ou 409, recebi $status. ${response%$'\n'*}"
}

# Os eventos das bordas devem aparecer só na listagem.
post 01 devin   9    20   2026-10-31T23:59:59Z
post 02 devin   2    5    2026-11-01T00:00:00Z
post 03 copilot 10   2.5  2026-11-15T10:00:00Z
post 04 bedrock 1000 0.25 2026-11-30T23:59:59Z
post 05 copilot 20   30   2026-12-01T00:00:00Z

summary=$(curl -fsS --max-time 15 "$developer_url/summary?month=2026-11") ||
  fail "falha na consulta do resumo de 2026-11"
jq -e --arg developer "$developer_id" '
  .developer_id == $developer and .month == "2026-11" and
  .total_cost_usd == 7.75 and .total_events == 3 and
  .last_activity == "2026-11-30T23:59:59Z" and
  .by_tool == {
    devin: {quantity: 2, cost_usd: 5, events: 1},
    copilot: {quantity: 10, cost_usd: 2.5, events: 1},
    bedrock: {quantity: 1000, cost_usd: 0.25, events: 1}
  }
' <<< "$summary" > /dev/null || fail "resumo de 2026-11 inesperado: $summary"

ids='[]'
token=''
for ((page=1; page<=10; page++)); do
  params=(--data-urlencode 'limit=2')
  if [[ -n $token ]]; then
    params+=(--data-urlencode "next_token=$token")
  fi
  response=$(curl -fsS --max-time 15 --get "${params[@]}" "$developer_url/events") ||
    fail "falha na consulta da página $page"
  ids=$(jq -ce --argjson ids "$ids" '
    select(.items | type == "array" and length <= 2) | $ids + [.items[].event_id]
  ' <<< "$response") || fail "itens inválidos na página $page: $response"
  token=$(jq -er 'if has("next_token") then .next_token | strings else "" end' <<< "$response") ||
    fail "next_token inválido na página $page: $response"
  if [[ -z $token ]]; then
    break
  fi
done
[[ -z $token ]] || fail "a listagem não terminou em 10 páginas"

expected="[\"${id_prefix}05\",\"${id_prefix}04\",\"${id_prefix}03\",\"${id_prefix}02\",\"${id_prefix}01\"]"
[[ $ids == "$expected" ]] || fail "ordem ou IDs inesperados. Esperava $expected, recebi $ids"
printf 'Teste de ponta a ponta concluído.\n'
