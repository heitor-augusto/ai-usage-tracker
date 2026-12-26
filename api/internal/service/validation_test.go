package service

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

var testNow = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

const validEvent = `{
	"event_id": "8f14e45f-ceea-4c6a-a1b2-3d4e5f6a7b8c",
	"developer_id": "dev-123",
	"tool": "devin",
	"quantity": 12.5,
	"cost_usd": 28.13,
	"timestamp": "2026-12-15T10:30:00Z"
}`

// inputWith parte do evento válido e troca um campo. Valor vazio remove o campo.
func inputWith(t *testing.T, field, value string) EventInput {
	t.Helper()
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(validEvent), &fields); err != nil {
		t.Fatal(err)
	}
	if value == "" {
		delete(fields, field)
	} else {
		fields[field] = json.RawMessage(value)
	}
	body, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	return decodeInput(t, string(body))
}

func decodeInput(t *testing.T, body string) EventInput {
	t.Helper()
	var input EventInput
	if err := json.Unmarshal([]byte(body), &input); err != nil {
		t.Fatal(err)
	}
	return input
}

func TestParseEventValid(t *testing.T) {
	event, err := parseEvent(decodeInput(t, validEvent), testNow)
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if event.DeveloperID != "dev-123" || event.Tool != "devin" || event.Quantity != 12.5 || event.CostUSD != 28.13 {
		t.Errorf("evento convertido errado: %+v", event)
	}
	if want := time.Date(2026, 12, 15, 10, 30, 0, 0, time.UTC); !event.Timestamp.Equal(want) {
		t.Errorf("timestamp = %v, esperado %v", event.Timestamp, want)
	}
}

func TestParseEventFieldRules(t *testing.T) {
	tests := []struct {
		name  string
		field string
		value string
		valid bool
	}{
		{"event_id ausente", "event_id", "", false},
		{"event_id não é UUID", "event_id", `"abc"`, false},
		{"event_id entre chaves", "event_id", `"{8f14e45f-ceea-4c6a-a1b2-3d4e5f6a7b8c}"`, false},
		{"event_id numérico", "event_id", `123`, false},
		{"developer_id ausente", "developer_id", "", false},
		{"developer_id só com espaços", "developer_id", `"   "`, false},
		{"developer_id que o navegador trata como pasta", "developer_id", `".."`, false},
		{"developer_id com símbolos permitidos", "developer_id", `"Alice.Dev_123@time-a"`, true},
		{"developer_id com separador do token", "developer_id", `"dev|alice"`, false},
		{"developer_id com barras", "developer_id", `"../../alice"`, false},
		{"developer_id com acento", "developer_id", `"João"`, false},
		{"developer_id com espaço interno", "developer_id", `"dev alice"`, false},
		{"developer_id com um ponto", "developer_id", `"."`, false},
		{"developer_id no limite", "developer_id", `"` + strings.Repeat("a", 128) + `"`, true},
		{"developer_id acima do limite", "developer_id", `"` + strings.Repeat("a", 129) + `"`, false},
		{"tool desconhecida", "tool", `"chatgpt"`, false},
		{"tool com maiúscula", "tool", `"Devin"`, false},
		{"quantity ausente", "quantity", "", false},
		{"quantity zero", "quantity", `0`, false},
		{"quantity negativa", "quantity", `-1`, false},
		{"quantity em texto", "quantity", `"10"`, false},
		{"quantity grande demais para o DynamoDB", "quantity", `1e200`, false},
		{"cost_usd ausente", "cost_usd", "", false},
		{"cost_usd nulo", "cost_usd", `null`, false},
		{"cost_usd negativo", "cost_usd", `-0.01`, false},
		{"cost_usd menor que a precisão do resumo", "cost_usd", `0.0000004`, false},
		{"cost_usd zero é aceito", "cost_usd", `0`, true},
		{"timestamp ausente", "timestamp", "", false},
		{"timestamp sem fuso", "timestamp", `"2026-12-15T10:30:00"`, false},
		{"timestamp com fuso de +24 horas", "timestamp", `"2026-12-15T10:30:00+24:00"`, false},
		{"timestamp com fuso de -24 horas", "timestamp", `"2026-12-15T10:30:00-24:00"`, false},
		{"timestamp com 60 minutos no fuso", "timestamp", `"2026-12-15T10:30:00+00:60"`, false},
		{"timestamp com fuso no limite positivo", "timestamp", `"2026-12-15T10:30:00.123+23:59"`, true},
		{"timestamp com fuso no limite negativo", "timestamp", `"2026-12-15T10:30:00-23:59"`, true},
		{"timestamp com fuso zero", "timestamp", `"2026-12-15T10:30:00+00:00"`, true},
		{"timestamp em data inexistente", "timestamp", `"2026-02-30T10:30:00Z"`, false},
		{"timestamp exatamente agora", "timestamp", `"2026-12-20T12:00:00Z"`, true},
		{"timestamp um segundo no futuro", "timestamp", `"2026-12-20T12:00:01Z"`, false},
		{"timestamp futuro disfarçado pelo fuso", "timestamp", `"2026-12-20T11:00:00-03:00"`, false},
		{"timestamp que vira ano negativo em UTC", "timestamp", `"0000-01-01T00:00:00+05:00"`, false},
		{"timestamp passado com fuso", "timestamp", `"2026-12-20T14:00:00+03:00"`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseEvent(inputWith(t, tt.field, tt.value), testNow)
			if tt.valid {
				if err != nil {
					t.Fatalf("deveria ser válido, mas: %v", err)
				}
				return
			}
			var validation *ValidationError
			if !errors.As(err, &validation) {
				t.Fatalf("esperava ValidationError, recebeu %v", err)
			}
			if len(validation.Fields) != 1 || validation.Fields[0].Field != tt.field {
				t.Errorf("esperava só um erro em %s, recebeu %+v", tt.field, validation.Fields)
			}
		})
	}
}

func TestParseEventReportsEveryError(t *testing.T) {
	input := decodeInput(t, `{"event_id": 1, "tool": "x", "quantity": "a", "cost_usd": -1, "timestamp": "ontem"}`)

	_, err := parseEvent(input, testNow)

	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("esperava ValidationError, recebeu %v", err)
	}
	var fields []string
	for _, f := range validation.Fields {
		fields = append(fields, f.Field)
	}
	want := []string{"event_id", "developer_id", "tool", "quantity", "cost_usd", "timestamp"}
	if !reflect.DeepEqual(fields, want) {
		t.Errorf("campos com erro = %v, esperado %v", fields, want)
	}
}

func TestParseEventNormalizes(t *testing.T) {
	event, err := parseEvent(inputWith(t, "event_id", `"8F14E45F-CEEA-4C6A-A1B2-3D4E5F6A7B8C"`), testNow)
	if err != nil {
		t.Fatal(err)
	}
	if event.EventID != "8f14e45f-ceea-4c6a-a1b2-3d4e5f6a7b8c" {
		t.Errorf("event_id não foi normalizado: %s", event.EventID)
	}

	event, err = parseEvent(inputWith(t, "timestamp", `"2026-11-30T23:30:00-03:00"`), testNow)
	if err != nil {
		t.Fatal(err)
	}
	if got := event.Timestamp.Format(time.RFC3339); got != "2026-12-01T02:30:00Z" {
		t.Errorf("timestamp em UTC = %s", got)
	}
}
