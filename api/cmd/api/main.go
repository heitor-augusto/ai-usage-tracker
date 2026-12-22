package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"

	"github.com/heitor-augusto/ai-usage-tracker/api/internal/handler"
	"github.com/heitor-augusto/ai-usage-tracker/api/internal/repository"
	"github.com/heitor-augusto/ai-usage-tracker/api/internal/service"
)

const shutdownTimeout = 10 * time.Second

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("API encerrada com erro", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	// ctx é cancelado quando o processo recebe Ctrl+C ou docker stop.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	port := env("PORT", "8080")
	table := env("DYNAMODB_TABLE", "usage-events")
	endpoint := os.Getenv("DYNAMODB_ENDPOINT") // vazio: usa o endpoint real da AWS

	// Região e credenciais vêm das variáveis padrão AWS_REGION, AWS_ACCESS_KEY_ID
	// e AWS_SECRET_ACCESS_KEY.
	awsConfig, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return fmt.Errorf("carregar configuração da AWS: %w", err)
	}
	client := dynamodb.NewFromConfig(awsConfig, func(o *dynamodb.Options) {
		if endpoint != "" {
			o.BaseEndpoint = &endpoint
		}
	})

	repo := repository.NewDynamoDB(client, table)
	svc := service.New(repo, time.Now)
	server := &http.Server{
		Addr:              ":" + port,
		Handler:           handler.New(svc, repo.Ping, logger),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() { serverErr <- server.ListenAndServe() }()
	logger.Info("API no ar", "port", port, "table", table, "endpoint", endpoint)

	select {
	case err := <-serverErr:
		return fmt.Errorf("servidor HTTP: %w", err)
	case <-ctx.Done():
	}

	// Para de aceitar conexões e espera as requisições em andamento terminarem.
	logger.Info("encerrando")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("encerrar servidor: %w", err)
	}
	if err := <-serverErr; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("servidor HTTP: %w", err)
	}
	return nil
}

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
