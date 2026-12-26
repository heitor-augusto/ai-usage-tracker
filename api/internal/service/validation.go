package service

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/heitor-augusto/ai-usage-tracker/api/internal/model"
)

const (
	maxDeveloperIDLength = 128

	// Faixa aceita para valores numéricos. O DynamoDB rejeita números extremos,
	// e sem esse limite um erro do cliente viraria um 500. O mínimo é a menor
	// casa que o resumo mostra: abaixo dele, um custo apareceria como zero.
	minNumber = 1e-6
	maxNumber = 1e15
)

var developerIDPattern = regexp.MustCompile(`^[A-Za-z0-9._@-]+$`)

// O time.Parse aceita 24 horas ou 60 minutos no deslocamento do fuso.
var timestampZonePattern = regexp.MustCompile(`(Z|[+-]([01][0-9]|2[0-3]):[0-5][0-9])$`)

// EventInput é o corpo do POST /events ainda sem conversão de tipos.
//
// Os campos são json.RawMessage para que cada um seja convertido separadamente.
// Com tipos comuns (string, float64), o encoding/json informaria apenas o
// primeiro campo de tipo errado, e a API precisa devolver todos os erros.
type EventInput struct {
	EventID     json.RawMessage `json:"event_id"`
	DeveloperID json.RawMessage `json:"developer_id"`
	Tool        json.RawMessage `json:"tool"`
	Quantity    json.RawMessage `json:"quantity"`
	CostUSD     json.RawMessage `json:"cost_usd"`
	Timestamp   json.RawMessage `json:"timestamp"`
}

type FieldError struct {
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
}

// ValidationError reúne todos os problemas encontrados em um evento.
type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string {
	messages := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		messages[i] = f.Field + ": " + f.Message
	}
	return "evento inválido: " + strings.Join(messages, "; ")
}

// parseEvent converte e valida o evento, acumulando os erros de todos os campos.
// Recebe now como parâmetro para que a regra de data futura seja testável.
func parseEvent(in EventInput, now time.Time) (model.Event, error) {
	var event model.Event
	var errs []FieldError
	fail := func(field, message string) {
		errs = append(errs, FieldError{Field: field, Message: message})
	}

	if s, problem := parseString(in.EventID); problem != "" {
		fail("event_id", problem)
	} else if id, err := uuid.Parse(s); err != nil || len(s) != 36 {
		// uuid.Parse também aceita formatos como {uuid} e urn:uuid:...; o
		// tamanho 36 restringe ao formato padrão com hífens.
		fail("event_id", "deve ser um UUID válido")
	} else {
		event.EventID = id.String() // em minúsculas: o mesmo UUID gera sempre a mesma chave
	}

	if s, problem := parseString(in.DeveloperID); problem != "" {
		fail("developer_id", problem)
	} else if problem := CheckDeveloperID(s); problem != "" {
		fail("developer_id", problem)
	} else {
		event.DeveloperID = s
	}

	if s, problem := parseString(in.Tool); problem != "" {
		fail("tool", problem)
	} else if !slices.Contains(model.Tools, s) {
		fail("tool", "deve ser um de: "+strings.Join(model.Tools, ", "))
	} else {
		event.Tool = s
	}

	if n, problem := parseNumber(in.Quantity); problem != "" {
		fail("quantity", problem)
	} else if n <= 0 {
		fail("quantity", "deve ser maior que 0")
	} else if !supportedNumber(n) {
		fail("quantity", "está fora do intervalo suportado")
	} else {
		event.Quantity = n
	}

	if n, problem := parseNumber(in.CostUSD); problem != "" {
		fail("cost_usd", problem)
	} else if n < 0 {
		fail("cost_usd", "deve ser maior ou igual a 0")
	} else if !supportedNumber(n) {
		fail("cost_usd", "está fora do intervalo suportado")
	} else {
		event.CostUSD = n
	}

	if s, problem := parseString(in.Timestamp); problem != "" {
		fail("timestamp", problem)
	} else if t, err := time.Parse(time.RFC3339, s); err != nil || !timestampZonePattern.MatchString(s) {
		fail("timestamp", "deve estar no formato ISO-8601 com fuso, ex.: 2026-12-15T10:30:00Z")
	} else if t.After(now) {
		fail("timestamp", "não pode estar no futuro")
	} else if t.UTC().Year() < 1 {
		// Fora de 4 dígitos, o ano quebraria a ordem da sort key.
		fail("timestamp", "tem um ano inválido")
	} else {
		event.Timestamp = t.UTC()
	}

	if len(errs) > 0 {
		return model.Event{}, &ValidationError{Fields: errs}
	}
	return event, nil
}

// CheckDeveloperID devolve o problema do identificador, ou "" se for válido. É
// usada na gravação e na consulta, para as duas aceitarem os mesmos valores.
func CheckDeveloperID(id string) string {
	switch {
	case id == "":
		return "não pode ser vazio"
	case id == "." || id == "..":
		// Em uma URL, "." e ".." são navegação entre pastas: o evento seria
		// gravado, mas nunca poderia ser consultado.
		return "não pode ser . ou .."
	case len(id) > maxDeveloperIDLength:
		return "deve ter no máximo 128 caracteres"
	case !developerIDPattern.MatchString(id):
		return "deve conter só letras de A a Z (maiúsculas ou minúsculas), números e . _ @ -"
	}
	return ""
}

func isMissing(raw json.RawMessage) bool {
	return len(raw) == 0 || string(raw) == "null"
}

func parseString(raw json.RawMessage) (value, problem string) {
	if isMissing(raw) {
		return "", "é obrigatório"
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", "deve ser um texto"
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return "", "não pode ser vazio"
	}
	return value, ""
}

func parseNumber(raw json.RawMessage) (value float64, problem string) {
	if isMissing(raw) {
		return 0, "é obrigatório"
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		return 0, "deve ser um número"
	}
	return value, ""
}

func supportedNumber(n float64) bool {
	return n == 0 || (n >= minNumber && n <= maxNumber)
}
