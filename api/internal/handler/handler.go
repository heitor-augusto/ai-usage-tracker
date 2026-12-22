// Package handler traduz HTTP para chamadas ao serviço e erros para status HTTP.
package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/heitor-augusto/ai-usage-tracker/api/internal/model"
	"github.com/heitor-augusto/ai-usage-tracker/api/internal/service"
)

const (
	defaultLimit  = 20
	maxLimit      = 100
	maxBodyBytes  = 64 << 10
	healthTimeout = 2 * time.Second

	// Menor que o WriteTimeout do servidor, para o cliente receber uma resposta
	// em vez de uma conexão cortada.
	requestTimeout = 10 * time.Second
)

type Handler struct {
	service *service.Service
	ping    func(context.Context) error
	logger  *slog.Logger
}

// New monta as rotas da API. ping verifica o acesso ao banco e é usado no /health.
func New(svc *service.Service, ping func(context.Context) error, logger *slog.Logger) http.Handler {
	return newHandler(svc, ping, logger, requestTimeout)
}

func newHandler(svc *service.Service, ping func(context.Context) error, logger *slog.Logger, timeout time.Duration) http.Handler {
	h := &Handler{service: svc, ping: ping, logger: logger}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /events", h.createEvent)
	mux.HandleFunc("GET /developers/{developer_id}/events", h.listEvents)
	mux.HandleFunc("GET /developers/{developer_id}/summary", h.getSummary)
	mux.HandleFunc("GET /health", h.health)

	return logRequests(logger, limitDuration(mux, timeout))
}

func (h *Handler) createEvent(w http.ResponseWriter, r *http.Request) {
	var input service.EventInput
	if err := decodeBody(w, r, &input); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			h.writeError(w, http.StatusRequestEntityTooLarge, "", "corpo da requisição muito grande")
			return
		}
		h.writeError(w, http.StatusBadRequest, "body", "deve ser um objeto JSON válido")
		return
	}

	event, err := h.service.Register(r.Context(), input)
	if err != nil {
		h.handleError(w, r, err)
		return
	}
	h.writeJSON(w, http.StatusCreated, event)
}

type eventResponse struct {
	EventID   string    `json:"event_id"`
	Tool      string    `json:"tool"`
	Quantity  float64   `json:"quantity"`
	CostUSD   float64   `json:"cost_usd"`
	Timestamp time.Time `json:"timestamp"`
}

type eventsResponse struct {
	Items     []eventResponse `json:"items"`
	NextToken string          `json:"next_token,omitempty"`
}

func (h *Handler) listEvents(w http.ResponseWriter, r *http.Request) {
	developerID, ok := h.developerID(w, r)
	if !ok {
		return
	}
	query, ok := h.query(w, r)
	if !ok {
		return
	}
	limit := defaultLimit
	if query.Has("limit") {
		n, err := strconv.Atoi(query.Get("limit"))
		if err != nil || n < 1 || n > maxLimit {
			h.writeError(w, http.StatusBadRequest, "limit", fmt.Sprintf("deve ser um número inteiro entre 1 e %d", maxLimit))
			return
		}
		limit = n
	}

	page, err := h.service.Events(r.Context(), developerID, limit, query.Get("next_token"))
	if err != nil {
		h.handleError(w, r, err)
		return
	}

	response := eventsResponse{Items: make([]eventResponse, len(page.Items)), NextToken: page.NextToken}
	for i, e := range page.Items {
		response.Items[i] = eventResponse{
			EventID: e.EventID, Tool: e.Tool, Quantity: e.Quantity, CostUSD: e.CostUSD, Timestamp: e.Timestamp,
		}
	}
	h.writeJSON(w, http.StatusOK, response)
}

func (h *Handler) getSummary(w http.ResponseWriter, r *http.Request) {
	developerID, ok := h.developerID(w, r)
	if !ok {
		return
	}
	query, ok := h.query(w, r)
	if !ok {
		return
	}
	month := h.service.CurrentMonth()
	if query.Has("month") {
		parsed, err := time.Parse("2006-01", query.Get("month"))
		if err != nil {
			h.writeError(w, http.StatusBadRequest, "month", "deve estar no formato AAAA-MM, ex.: 2026-12")
			return
		}
		month = parsed
	}

	summary, err := h.service.Summary(r.Context(), developerID, month)
	if err != nil {
		h.handleError(w, r, err)
		return
	}
	h.writeJSON(w, http.StatusOK, summary)
}

func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), healthTimeout)
	defer cancel()

	if err := h.ping(ctx); err != nil {
		h.logger.ErrorContext(ctx, "health check falhou", "request_id", requestID(ctx), "error", err)
		h.writeError(w, http.StatusServiceUnavailable, "", "DynamoDB indisponível")
		return
	}
	h.writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) developerID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := strings.TrimSpace(r.PathValue("developer_id"))
	if problem := service.CheckDeveloperID(id); problem != "" {
		h.writeError(w, http.StatusBadRequest, "developer_id", problem)
		return "", false
	}
	return id, true
}

// query lê os parâmetros da URL. r.URL.Query() ignoraria os malformados, e a
// resposta usaria o valor padrão sem avisar.
func (h *Handler) query(w http.ResponseWriter, r *http.Request) (url.Values, bool) {
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "", "parâmetros da URL malformados")
		return nil, false
	}
	return values, true
}

// limitDuration cancela a operação no banco que passar do prazo.
func limitDuration(next http.Handler, timeout time.Duration) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// decodeBody exige exatamente um objeto JSON no corpo.
func decodeBody(w http.ResponseWriter, r *http.Request, target *service.EventInput) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	// Ponteiro para diferenciar o corpo "null" de um objeto vazio.
	var input *service.EventInput
	if err := decoder.Decode(&input); err != nil {
		return err
	}
	if input == nil {
		return errors.New("corpo nulo")
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		if err != nil {
			return err
		}
		return errors.New("conteúdo após o objeto JSON")
	}
	*target = *input
	return nil
}

// handleError é o único lugar que associa erros da aplicação a status HTTP.
func (h *Handler) handleError(w http.ResponseWriter, r *http.Request, err error) {
	var validation *service.ValidationError
	switch {
	case errors.As(err, &validation):
		h.logger.InfoContext(r.Context(), "evento rejeitado", "request_id", requestID(r.Context()), "errors", validation.Fields)
		h.writeJSON(w, http.StatusBadRequest, errorResponse{Errors: validation.Fields})
	case errors.Is(err, model.ErrInvalidToken):
		h.writeError(w, http.StatusBadRequest, "next_token", "é inválido")
	case errors.Is(err, model.ErrNotFound):
		h.writeError(w, http.StatusNotFound, "developer_id", "nenhum evento encontrado")
	case errors.Is(err, model.ErrDuplicateEvent):
		h.writeError(w, http.StatusConflict, "event_id", "já foi registrado")
	case errors.Is(err, context.DeadlineExceeded):
		h.logger.ErrorContext(r.Context(), "tempo esgotado", "request_id", requestID(r.Context()), "error", err)
		h.writeError(w, http.StatusServiceUnavailable, "", "o banco demorou para responder, tente de novo")
	default:
		// O detalhe vai para o log; o cliente recebe uma mensagem genérica.
		h.logger.ErrorContext(r.Context(), "erro interno", "request_id", requestID(r.Context()), "error", err)
		h.writeError(w, http.StatusInternalServerError, "", "erro interno")
	}
}

type errorResponse struct {
	Errors []service.FieldError `json:"errors"`
}

func (h *Handler) writeError(w http.ResponseWriter, status int, field, message string) {
	h.writeJSON(w, status, errorResponse{Errors: []service.FieldError{{Field: field, Message: message}}})
}

func (h *Handler) writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		h.logger.Error("escrever resposta", "error", err)
	}
}
