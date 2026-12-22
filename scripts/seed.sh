#!/usr/bin/env bash
# Popula a API com eventos de demonstração: 18 válidos e 3 inválidos.
#
# As datas são relativas ao momento da execução, para o mês corrente sempre ter
# dados. Os event_ids são fixos: rodar de novo devolve 409 e não duplica nada.
set -euo pipefail

API_URL="${API_URL:-http://localhost:8080}"
NOW=$(date +%s)
FAILURES=0

# Data em UTC de N horas atrás. A segunda forma é para o date do macOS.
hours_ago() {
  local epoch=$((NOW - $1 * 3600))
  date -u -d "@$epoch" +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -r "$epoch" +%Y-%m-%dT%H:%M:%SZ
}

# post <descrição> <status aceitos> <json>
post() {
  local response status body
  response=$(curl -sS --max-time 15 -w $'\n%{http_code}' -X POST "$API_URL/events" \
    -H 'Content-Type: application/json' -d "$3")
  status=${response##*$'\n'}
  body=$(printf '%s' "${response%$'\n'*}") # $(...) tira a quebra de linha final
  echo "[$status] $1"
  if [[ $status == 400 ]]; then
    echo "      $body"
  fi
  if [[ " $2 " != *" $status "* ]]; then
    echo "      ERRO: esperava $2. Resposta: $body"
    FAILURES=$((FAILURES + 1))
  fi
}

# event <número> <developer> <ferramenta> <quantidade> <custo> <horas atrás>
event() {
  local id
  id=$(printf '00000000-0000-4000-8000-%012d' "$1")
  post "$2 $3 há $6h" "201 409" "{
    \"event_id\": \"$id\", \"developer_id\": \"$2\", \"tool\": \"$3\",
    \"quantity\": $4, \"cost_usd\": $5, \"timestamp\": \"$(hours_ago "$6")\"
  }"
}

echo "== Eventos válidos (201, ou 409 se o seed já rodou) =="
# dev-123 tem mais de 10 eventos, o suficiente para o "Carregar mais" da tela.
event 1  dev-123 devin   2.0    4.50  1
event 2  dev-123 copilot 15     0.60  2
event 3  dev-123 bedrock 52000  19.87 5
event 4  dev-123 devin   12.5   28.13 9
event 5  dev-123 copilot 42     1.68  20
event 6  dev-123 bedrock 8400   0.0126 26
event 7  dev-123 devin   4.0    9.00  30
event 8  dev-123 copilot 8      0.32  44
event 9  dev-123 devin   6.5    14.63 840
event 10 dev-123 bedrock 31000  11.85 900
event 11 dev-123 copilot 120    4.80  1000
event 12 dev-123 devin   1.0    2.25  1600
event 13 dev-456 copilot 230    9.20  3
event 14 dev-456 copilot 95     3.80  28
event 15 dev-456 bedrock 76000  29.04 860
event 16 dev-789 bedrock 152000 58.08 4
event 17 dev-789 devin   3.5    7.88  31
event 18 dev-789 bedrock 9000   3.44  1100

echo
echo "== Eventos inválidos (400) =="
post "ferramenta desconhecida e quantidade zero" "400" "{
  \"event_id\": \"00000000-0000-4000-8000-000000000101\", \"developer_id\": \"dev-123\",
  \"tool\": \"chatgpt\", \"quantity\": 0, \"cost_usd\": 1, \"timestamp\": \"$(hours_ago 1)\"
}"
post "data no futuro e custo negativo" "400" "{
  \"event_id\": \"00000000-0000-4000-8000-000000000102\", \"developer_id\": \"dev-123\",
  \"tool\": \"devin\", \"quantity\": 1, \"cost_usd\": -5, \"timestamp\": \"$(hours_ago -48)\"
}"
post "todos os campos ausentes" "400" "{}"

echo
if ((FAILURES > 0)); then
  echo "Seed terminou com $FAILURES resposta(s) inesperada(s)."
  exit 1
fi
echo "Seed concluído. Abra http://localhost:4200 e consulte dev-123."
