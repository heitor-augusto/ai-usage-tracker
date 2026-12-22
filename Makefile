.PHONY: up down seed test test-integration test-e2e

up: ## Sobe tudo e espera ficar pronto
	docker compose up --build -d --wait

down: ## Derruba tudo e apaga os dados
	docker compose down -v

seed: ## Popula a API com dados de demonstração
	./scripts/seed.sh

test: ## Testes unitários do backend e do frontend
	cd api && go vet ./... && go test ./...
	cd frontend && npm ci && npm test -- --watch=false

test-integration: ## Testes do repositório contra o LocalStack (exige "make up")
	cd api && DYNAMODB_TEST_ENDPOINT=http://localhost:4566 go test -count=1 ./internal/repository

test-e2e: ## Teste de ponta a ponta pelo nginx (exige "make up")
	./scripts/test-e2e.sh
