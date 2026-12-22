// Package model contém os tipos de domínio compartilhados pelas camadas da API.
package model

import (
	"errors"
	"time"
)

const (
	ToolDevin   = "devin"
	ToolCopilot = "copilot"
	ToolBedrock = "bedrock"
)

// Tools lista as ferramentas aceitas, na ordem em que aparecem nas mensagens.
var Tools = []string{ToolDevin, ToolCopilot, ToolBedrock}

var (
	ErrDuplicateEvent = errors.New("event_id já registrado")
	ErrNotFound       = errors.New("developer sem dados")
	ErrInvalidToken   = errors.New("next_token inválido")
)

// Event é um evento de consumo já validado. Timestamp está sempre em UTC.
type Event struct {
	EventID     string    `json:"event_id"`
	DeveloperID string    `json:"developer_id"`
	Tool        string    `json:"tool"`
	Quantity    float64   `json:"quantity"`
	CostUSD     float64   `json:"cost_usd"`
	Timestamp   time.Time `json:"timestamp"`
}

// EventPage é uma página da listagem. NextToken vazio indica a última página.
type EventPage struct {
	Items     []Event
	NextToken string
}

type ToolUsage struct {
	Quantity float64 `json:"quantity"`
	CostUSD  float64 `json:"cost_usd"`
	Events   int     `json:"events"`
}

// Summary é o consumo de uma pessoa em um mês. LastActivity é nil quando não
// houve evento no mês.
type Summary struct {
	DeveloperID  string               `json:"developer_id"`
	Month        string               `json:"month"`
	TotalCostUSD float64              `json:"total_cost_usd"`
	TotalEvents  int                  `json:"total_events"`
	ByTool       map[string]ToolUsage `json:"by_tool"`
	LastActivity *time.Time           `json:"last_activity"`
}
