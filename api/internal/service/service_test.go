package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/heitor-augusto/ai-usage-tracker/api/internal/model"
)

var december = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

func usage(tool string, quantity, cost float64, day int) model.Event {
	return model.Event{Tool: tool, Quantity: quantity, CostUSD: cost, Timestamp: december.AddDate(0, 0, day-1)}
}

func TestSummarize(t *testing.T) {
	// Fora de ordem de propósito: last_activity não pode depender da ordem.
	summary := summarize("dev-1", december, []model.Event{
		usage("devin", 2, 0.1, 5),
		usage("copilot", 15, 0.6, 18),
		usage("devin", 3.5, 0.2, 10),
	})

	if summary.Month != "2026-12" || summary.DeveloperID != "dev-1" {
		t.Errorf("identificação errada: %+v", summary)
	}
	if summary.TotalEvents != 3 {
		t.Errorf("total_events = %d, esperado 3", summary.TotalEvents)
	}
	if summary.TotalCostUSD != 0.9 {
		t.Errorf("total_cost_usd = %v, esperado 0.9", summary.TotalCostUSD)
	}
	// 0.1 + 0.2 em float64 é 0.30000000000000004; a resposta precisa ser 0.3.
	if got, want := summary.ByTool["devin"], (model.ToolUsage{Quantity: 5.5, CostUSD: 0.3, Events: 2}); got != want {
		t.Errorf("devin = %+v, esperado %+v", got, want)
	}
	if got, want := summary.ByTool["copilot"], (model.ToolUsage{Quantity: 15, CostUSD: 0.6, Events: 1}); got != want {
		t.Errorf("copilot = %+v, esperado %+v", got, want)
	}
	if got, ok := summary.ByTool["bedrock"]; !ok || got != (model.ToolUsage{}) {
		t.Errorf("bedrock deveria aparecer zerado, recebeu %+v (presente: %v)", got, ok)
	}
	if want := december.AddDate(0, 0, 17); summary.LastActivity == nil || !summary.LastActivity.Equal(want) {
		t.Errorf("last_activity = %v, esperado %v", summary.LastActivity, want)
	}
}

func TestSummarizeKeepsSubCentCosts(t *testing.T) {
	summary := summarize("dev-1", december, []model.Event{
		usage("bedrock", 100, 0.0004, 1),
		usage("bedrock", 100, 0.0004, 2),
	})
	if summary.TotalCostUSD != 0.0008 {
		t.Errorf("total_cost_usd = %v, esperado 0.0008", summary.TotalCostUSD)
	}
}

// stubRepository responde com dados fixos, para testar só as regras do serviço.
type stubRepository struct {
	all   []model.Event
	month []model.Event
	saved []model.Event
}

func (r *stubRepository) Save(_ context.Context, event model.Event) error {
	r.saved = append(r.saved, event)
	return nil
}

func (r *stubRepository) List(context.Context, string, int, string) (model.EventPage, error) {
	return model.EventPage{Items: r.all}, nil
}

func (r *stubRepository) ListMonth(context.Context, string, time.Time) ([]model.Event, error) {
	return r.month, nil
}

func newTestService(repo Repository) *Service {
	return New(repo, func() time.Time { return testNow })
}

func TestSummaryUnknownDeveloper(t *testing.T) {
	_, err := newTestService(&stubRepository{}).Summary(context.Background(), "dev-x", december)
	if !errors.Is(err, model.ErrNotFound) {
		t.Errorf("erro = %v, esperado ErrNotFound", err)
	}
}

func TestSummaryKnownDeveloperWithoutUsageInMonth(t *testing.T) {
	repo := &stubRepository{all: []model.Event{usage("devin", 1, 1, 1)}}

	summary, err := newTestService(repo).Summary(context.Background(), "dev-1", december)

	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if summary.TotalEvents != 0 || summary.LastActivity != nil {
		t.Errorf("esperava resumo zerado, recebeu %+v", summary)
	}
}

func TestEventsEmptyPage(t *testing.T) {
	svc := newTestService(&stubRepository{})

	if _, err := svc.Events(context.Background(), "dev-x", 20, ""); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("primeira página vazia: erro = %v, esperado ErrNotFound", err)
	}
	if _, err := svc.Events(context.Background(), "dev-1", 20, "token"); err != nil {
		t.Errorf("página seguinte vazia não é erro, recebeu %v", err)
	}
}

func TestRegisterDoesNotSaveInvalidEvent(t *testing.T) {
	repo := &stubRepository{}

	_, err := newTestService(repo).Register(context.Background(), inputWith(t, "quantity", `0`))

	if err == nil || len(repo.saved) != 0 {
		t.Errorf("evento inválido não pode ser gravado (erro: %v, gravados: %d)", err, len(repo.saved))
	}
}
