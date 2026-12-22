package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/heitor-augusto/ai-usage-tracker/api/internal/model"
	"github.com/heitor-augusto/ai-usage-tracker/api/internal/service"
)

const validBody = `{"event_id":"8f14e45f-ceea-4c6a-a1b2-3d4e5f6a7b8c","developer_id":"dev-123","tool":"devin",
	"quantity":12.5,"cost_usd":28.13,"timestamp":"2026-12-15T10:30:00Z"}`

// fakeRepository permite que cada teste escolha a resposta do armazenamento e
// verifique com quais parâmetros ele foi chamado.
type fakeRepository struct {
	page      model.EventPage
	err       error
	gotLimit  int
	gotMonth  time.Time
	saveCalls int
}

func (r *fakeRepository) Save(context.Context, model.Event) error {
	r.saveCalls++
	return r.err
}

func (r *fakeRepository) List(_ context.Context, _ string, limit int, _ string) (model.EventPage, error) {
	r.gotLimit = limit
	return r.page, r.err
}

func (r *fakeRepository) ListMonth(_ context.Context, _ string, month time.Time) ([]model.Event, error) {
	r.gotMonth = month
	return r.page.Items, r.err
}

type blockingRepository struct {
	fakeRepository
}

func (r *blockingRepository) List(ctx context.Context, _ string, _ int, _ string) (model.EventPage, error) {
	<-ctx.Done()
	return model.EventPage{}, fmt.Errorf("listar eventos: %w", ctx.Err())
}

func call(t *testing.T, repo *fakeRepository, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	now := func() time.Time { return time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC) }
	ping := func(context.Context) error { return repo.err }
	api := New(service.New(repo, now), ping, slog.New(slog.NewTextHandler(io.Discard, nil)))

	response := httptest.NewRecorder()
	api.ServeHTTP(response, httptest.NewRequest(method, path, strings.NewReader(body)))
	return response
}

func errorFields(t *testing.T, response *httptest.ResponseRecorder) []string {
	t.Helper()
	var body errorResponse
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("resposta de erro não é JSON: %v", err)
	}
	var fields []string
	for _, e := range body.Errors {
		fields = append(fields, e.Field)
	}
	return fields
}

func TestCreateEvent(t *testing.T) {
	repo := &fakeRepository{}
	response := call(t, repo, "POST", "/events", validBody)

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, corpo: %s", response.Code, response.Body)
	}
	if got := response.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, esperado nosniff", got)
	}
	if repo.saveCalls != 1 {
		t.Errorf("evento gravado %d vezes, esperado 1", repo.saveCalls)
	}
}

func TestCreateEventReturnsAllValidationErrors(t *testing.T) {
	body := strings.NewReplacer(`"devin"`, `"chatgpt"`, `12.5`, `0`).Replace(validBody)
	response := call(t, &fakeRepository{}, "POST", "/events", body)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, esperado 400", response.Code)
	}
	if got := strings.Join(errorFields(t, response), ","); got != "tool,quantity" {
		t.Errorf("campos com erro = %s, esperado tool,quantity", got)
	}
}

func TestCreateEventMalformedBody(t *testing.T) {
	for _, body := range []string{``, `{`, `null`, `[]`, `"texto"`, validBody + `{}`} {
		if response := call(t, &fakeRepository{}, "POST", "/events", body); response.Code != http.StatusBadRequest {
			t.Errorf("corpo %q: status = %d, esperado 400", body, response.Code)
		}
	}
}

func TestCreateEventBodyTooLarge(t *testing.T) {
	body := `{"developer_id":"` + strings.Repeat("a", maxBodyBytes) + `"}`
	if response := call(t, &fakeRepository{}, "POST", "/events", body); response.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, esperado 413", response.Code)
	}
}

func TestCreateEventDuplicate(t *testing.T) {
	response := call(t, &fakeRepository{err: model.ErrDuplicateEvent}, "POST", "/events", validBody)
	if response.Code != http.StatusConflict {
		t.Errorf("status = %d, esperado 409", response.Code)
	}
}

func TestInternalErrorHidesDetails(t *testing.T) {
	response := call(t, &fakeRepository{err: errors.New("senha do banco")}, "POST", "/events", validBody)
	if response.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, esperado 500", response.Code)
	}
	if strings.Contains(response.Body.String(), "senha") {
		t.Errorf("detalhe interno vazou na resposta: %s", response.Body)
	}
}

func TestListEventsLimit(t *testing.T) {
	tests := []struct {
		query     string
		status    int
		wantLimit int
	}{
		{"", http.StatusOK, 20},
		{"?limit=5", http.StatusOK, 5},
		{"?limit=100", http.StatusOK, 100},
		{"?limit=101", http.StatusBadRequest, 0},
		{"?limit=0", http.StatusBadRequest, 0},
		{"?limit=abc", http.StatusBadRequest, 0},
		{"?limit=", http.StatusBadRequest, 0},
		{"?limit=%ZZ", http.StatusBadRequest, 0},
	}
	for _, tt := range tests {
		repo := &fakeRepository{page: model.EventPage{Items: []model.Event{{EventID: "1"}}}}
		response := call(t, repo, "GET", "/developers/dev-1/events"+tt.query, "")
		if response.Code != tt.status || repo.gotLimit != tt.wantLimit {
			t.Errorf("%q: status %d e limit %d, esperado %d e %d", tt.query, response.Code, repo.gotLimit, tt.status, tt.wantLimit)
		}
	}
}

func TestSummaryMonth(t *testing.T) {
	repo := &fakeRepository{page: model.EventPage{Items: []model.Event{{EventID: "1", Tool: "devin"}}}}

	if response := call(t, repo, "GET", "/developers/dev-1/summary?month=2026-11", ""); response.Code != http.StatusOK {
		t.Fatalf("status = %d, esperado 200", response.Code)
	}
	if got := repo.gotMonth.Format("2006-01"); got != "2026-11" {
		t.Errorf("mês consultado = %s, esperado 2026-11", got)
	}

	call(t, repo, "GET", "/developers/dev-1/summary", "")
	if got := repo.gotMonth.Format("2006-01"); got != "2026-12" {
		t.Errorf("sem month deveria usar o mês corrente, usou %s", got)
	}

	for _, month := range []string{"abc", "2026-13", "2026-1", "2026-12-01"} {
		if response := call(t, repo, "GET", "/developers/dev-1/summary?month="+month, ""); response.Code != http.StatusBadRequest {
			t.Errorf("month=%s: status = %d, esperado 400", month, response.Code)
		}
	}
}

func TestUnknownDeveloper(t *testing.T) {
	for _, path := range []string{"/developers/dev-x/events", "/developers/dev-x/summary"} {
		if response := call(t, &fakeRepository{}, "GET", path, ""); response.Code != http.StatusNotFound {
			t.Errorf("%s: status = %d, esperado 404", path, response.Code)
		}
	}
}

func TestDatabaseTimeout(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	// Sem o limite da API, interrompe a espera com context.Canceled.
	watchdog := time.AfterFunc(time.Second, cancel)
	defer watchdog.Stop()

	api := newHandler(service.New(&blockingRepository{}, time.Now), nil,
		slog.New(slog.NewTextHandler(io.Discard, nil)), 10*time.Millisecond)
	request := httptest.NewRequestWithContext(ctx, "GET", "/developers/dev-1/events", nil)
	response := httptest.NewRecorder()
	api.ServeHTTP(response, request)

	if response.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, esperado 503", response.Code)
	}
}

func TestHealth(t *testing.T) {
	if response := call(t, &fakeRepository{}, "GET", "/health", ""); response.Code != http.StatusOK {
		t.Errorf("status = %d, esperado 200", response.Code)
	}
	if response := call(t, &fakeRepository{err: errors.New("fora do ar")}, "GET", "/health", ""); response.Code != http.StatusServiceUnavailable {
		t.Errorf("banco fora do ar: status = %d, esperado 503", response.Code)
	}
}
