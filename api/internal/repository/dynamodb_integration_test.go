package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/google/uuid"

	"github.com/heitor-augusto/ai-usage-tracker/api/internal/model"
)

// Estes testes usam um DynamoDB de verdade (LocalStack) e só rodam quando
// DYNAMODB_TEST_ENDPOINT está definida. Ver "make test-integration".
func newTestRepository(t *testing.T) *DynamoDB {
	t.Helper()
	endpoint := os.Getenv("DYNAMODB_TEST_ENDPOINT")
	if endpoint == "" {
		t.Skip("DYNAMODB_TEST_ENDPOINT não definida")
	}
	client := dynamodb.New(dynamodb.Options{
		Region:       "us-east-1",
		BaseEndpoint: &endpoint,
		Credentials: aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
			return aws.Credentials{AccessKeyID: "test", SecretAccessKey: "test"}, nil
		}),
	})

	// Uma tabela por teste: um não enxerga os dados do outro nem os da aplicação.
	table := "test-" + uuid.NewString()
	_, err := client.CreateTable(context.Background(), &dynamodb.CreateTableInput{
		TableName:   &table,
		BillingMode: types.BillingModePayPerRequest,
		AttributeDefinitions: []types.AttributeDefinition{
			{AttributeName: aws.String("pk"), AttributeType: types.ScalarAttributeTypeS},
			{AttributeName: aws.String("sk"), AttributeType: types.ScalarAttributeTypeS},
		},
		KeySchema: []types.KeySchemaElement{
			{AttributeName: aws.String("pk"), KeyType: types.KeyTypeHash},
			{AttributeName: aws.String("sk"), KeyType: types.KeyTypeRange},
		},
	})
	if err != nil {
		t.Fatalf("criar tabela de teste: %v", err)
	}
	t.Cleanup(func() {
		_, _ = client.DeleteTable(context.Background(), &dynamodb.DeleteTableInput{TableName: &table})
	})
	return NewDynamoDB(client, table)
}

func eventAt(developerID, timestamp string) model.Event {
	t, err := time.Parse(time.RFC3339, timestamp)
	if err != nil {
		panic(err)
	}
	return model.Event{
		EventID: uuid.NewString(), DeveloperID: developerID, Tool: model.ToolDevin,
		Quantity: 1.5, CostUSD: 0.1, Timestamp: t,
	}
}

func save(t *testing.T, repo *DynamoDB, events ...model.Event) {
	t.Helper()
	for _, event := range events {
		if err := repo.Save(context.Background(), event); err != nil {
			t.Fatalf("gravar evento: %v", err)
		}
	}
}

func TestListOrderAndPagination(t *testing.T) {
	repo := newTestRepository(t)
	// Dois eventos no mesmo segundo, um deles com fração, e um empate exato.
	oldest := eventAt("dev-1", "2026-12-01T10:00:00Z")
	middle := eventAt("dev-1", "2026-12-01T10:00:00.5Z")
	newest := eventAt("dev-1", "2026-12-02T10:00:00Z")
	tied := eventAt("dev-1", "2026-12-02T10:00:00Z")
	save(t, repo, middle, newest, oldest, tied, eventAt("dev-2", "2026-12-03T10:00:00Z"))

	var got []model.Event
	token := ""
	for pages := 1; ; pages++ {
		page, err := repo.List(context.Background(), "dev-1", 2, token)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, page.Items...)
		token = page.NextToken
		if token == "" {
			// 4 eventos de 2 em 2: a segunda página já precisa saber que é a última.
			if pages != 2 {
				t.Errorf("percorreu %d páginas, esperado 2", pages)
			}
			break
		}
	}

	if len(got) != 4 {
		t.Fatalf("listou %d eventos, esperado 4", len(got))
	}
	for i := 1; i < len(got); i++ {
		if got[i].Timestamp.After(got[i-1].Timestamp) {
			t.Errorf("posição %d fora de ordem: %v depois de %v", i, got[i].Timestamp, got[i-1].Timestamp)
		}
	}
	if got[3] != oldest {
		t.Errorf("evento lido diferente do gravado: %+v, esperado %+v", got[3], oldest)
	}
}

func TestSaveRejectsDuplicateEventID(t *testing.T) {
	repo := newTestRepository(t)
	event := eventAt("dev-1", "2026-12-01T10:00:00Z")
	save(t, repo, event)

	// Mesmo event_id com outra data e outra pessoa: a chave do evento seria
	// diferente, então só a trava consegue barrar.
	duplicate := event
	duplicate.DeveloperID = "dev-2"
	duplicate.Timestamp = event.Timestamp.Add(-time.Hour)
	for _, e := range []model.Event{event, duplicate} {
		if err := repo.Save(context.Background(), e); !errors.Is(err, model.ErrDuplicateEvent) {
			t.Errorf("erro = %v, esperado ErrDuplicateEvent", err)
		}
	}

	if page, err := repo.List(context.Background(), "dev-2", 10, ""); err != nil || len(page.Items) != 0 {
		t.Errorf("a duplicata não pode deixar nada gravado: %+v, %v", page.Items, err)
	}
}

func TestListMonthBoundaries(t *testing.T) {
	repo := newTestRepository(t)
	first := eventAt("dev-1", "2026-12-01T00:00:00Z")
	last := eventAt("dev-1", "2026-12-31T23:59:59.999Z")
	save(t, repo, first, last,
		eventAt("dev-1", "2026-11-30T23:59:59.999Z"),
		eventAt("dev-1", "2027-01-01T00:00:00Z"),
	)

	events, err := repo.ListMonth(context.Background(), "dev-1", first.Timestamp)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0] != first || events[1] != last {
		t.Errorf("eventos de dezembro = %+v", events)
	}
}

// Garante que o resumo não para na primeira página de 1 MB do DynamoDB.
func TestListMonthReadsBeyondOneMegabyte(t *testing.T) {
	repo := newTestRepository(t)
	// O nome longo aumenta o item: 700 itens de ~2 KB passam de 1 MB.
	developerID := fmt.Sprintf("%01000d", 1)
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	const total = 700
	for i := range total {
		save(t, repo, eventAt(developerID, start.Add(time.Duration(i)*time.Minute).Format(time.RFC3339)))
	}

	events, err := repo.ListMonth(context.Background(), developerID, start)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != total {
		t.Errorf("leu %d eventos, esperado %d", len(events), total)
	}
}

func TestListRejectsInvalidToken(t *testing.T) {
	repo := newTestRepository(t)
	validKey := sortKey(eventAt("dev-2", "2026-12-01T10:00:00Z"))
	for _, token := range []string{"%%%", encodeToken("dev-1", "ontem#id"), encodeToken("dev-2", validKey)} {
		if _, err := repo.List(context.Background(), "dev-1", 10, token); !errors.Is(err, model.ErrInvalidToken) {
			t.Errorf("token %q: erro = %v, esperado ErrInvalidToken", token, err)
		}
	}
}
