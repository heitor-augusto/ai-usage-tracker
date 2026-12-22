// Package service contém as regras de negócio: validação do evento e cálculo do
// resumo mensal. Não conhece HTTP nem DynamoDB.
package service

import (
	"context"
	"math"
	"time"

	"github.com/heitor-augusto/ai-usage-tracker/api/internal/model"
)

// Repository é o que o serviço precisa do armazenamento. A interface fica do
// lado de quem usa, o que permite testar as regras sem um banco de verdade.
type Repository interface {
	Save(ctx context.Context, event model.Event) error
	List(ctx context.Context, developerID string, limit int, token string) (model.EventPage, error)
	ListMonth(ctx context.Context, developerID string, month time.Time) ([]model.Event, error)
}

type Service struct {
	repo Repository
	now  func() time.Time
}

func New(repo Repository, now func() time.Time) *Service {
	return &Service{repo: repo, now: now}
}

// Register valida e grava um evento. Retorna *ValidationError se os dados forem
// inválidos e model.ErrDuplicateEvent se o event_id já existir.
func (s *Service) Register(ctx context.Context, in EventInput) (model.Event, error) {
	event, err := parseEvent(in, s.now())
	if err != nil {
		return model.Event{}, err
	}
	if err := s.repo.Save(ctx, event); err != nil {
		return model.Event{}, err
	}
	return event, nil
}

// Events lista os eventos do mais recente para o mais antigo. Retorna
// model.ErrNotFound se a pessoa não tiver nenhum evento.
func (s *Service) Events(ctx context.Context, developerID string, limit int, token string) (model.EventPage, error) {
	page, err := s.repo.List(ctx, developerID, limit, token)
	if err != nil {
		return model.EventPage{}, err
	}
	// Só a primeira página vazia significa que a pessoa não tem dados.
	if len(page.Items) == 0 && token == "" {
		return model.EventPage{}, model.ErrNotFound
	}
	return page, nil
}

// CurrentMonth é o mês usado quando a consulta não informa um. Usa UTC, como os
// timestamps gravados.
func (s *Service) CurrentMonth() time.Time {
	return s.now().UTC()
}

// Summary calcula o consumo do mês. Uma pessoa conhecida sem eventos no mês
// recebe um resumo zerado; uma pessoa sem nenhum evento recebe ErrNotFound.
func (s *Service) Summary(ctx context.Context, developerID string, month time.Time) (model.Summary, error) {
	events, err := s.repo.ListMonth(ctx, developerID, month)
	if err != nil {
		return model.Summary{}, err
	}
	if len(events) == 0 {
		if _, err := s.Events(ctx, developerID, 1, ""); err != nil {
			return model.Summary{}, err
		}
	}
	return summarize(developerID, month, events), nil
}

func summarize(developerID string, month time.Time, events []model.Event) model.Summary {
	summary := model.Summary{
		DeveloperID: developerID,
		Month:       month.Format("2006-01"),
		ByTool:      make(map[string]model.ToolUsage, len(model.Tools)),
	}
	// Todas as ferramentas aparecem na resposta, mesmo as que não foram usadas.
	for _, tool := range model.Tools {
		summary.ByTool[tool] = model.ToolUsage{}
	}

	for _, event := range events {
		usage := summary.ByTool[event.Tool]
		usage.Quantity += event.Quantity
		usage.CostUSD += event.CostUSD
		usage.Events++
		summary.ByTool[event.Tool] = usage

		summary.TotalCostUSD += event.CostUSD
		summary.TotalEvents++

		if summary.LastActivity == nil || event.Timestamp.After(*summary.LastActivity) {
			timestamp := event.Timestamp
			summary.LastActivity = &timestamp
		}
	}

	// Arredonda só no fim, para não acumular erro de arredondamento.
	for tool, usage := range summary.ByTool {
		usage.Quantity = round(usage.Quantity)
		usage.CostUSD = round(usage.CostUSD)
		summary.ByTool[tool] = usage
	}
	summary.TotalCostUSD = round(summary.TotalCostUSD)
	return summary
}

// round remove o ruído de ponto flutuante (0.1 + 0.2 = 0.30000000000000004).
// Mantém 6 casas porque uma chamada de IA pode custar menos de um centavo.
func round(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
