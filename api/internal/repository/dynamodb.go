// Package repository guarda e consulta os eventos no DynamoDB.
//
// A tabela tem dois tipos de item:
//
//	Evento:  pk = DEV#<developer_id>   sk = <timestamp>#<event_id>
//	Trava:   pk = EVENT#<event_id>     sk = EVENT
//
// O item de evento atende às consultas. O item de trava existe apenas para
// garantir que um event_id seja gravado uma única vez em toda a tabela.
package repository

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/heitor-augusto/ai-usage-tracker/api/internal/model"
)

// sortKeyTime tem tamanho fixo (sempre 9 casas decimais e UTC). Isso faz a ordem
// alfabética da chave ser igual à ordem cronológica.
const sortKeyTime = "2006-01-02T15:04:05.000000000Z"

type eventItem struct {
	PK          string  `dynamodbav:"pk"`
	SK          string  `dynamodbav:"sk"`
	EventID     string  `dynamodbav:"event_id"`
	DeveloperID string  `dynamodbav:"developer_id"`
	Tool        string  `dynamodbav:"tool"`
	Quantity    float64 `dynamodbav:"quantity"`
	CostUSD     float64 `dynamodbav:"cost_usd"`
	Timestamp   string  `dynamodbav:"timestamp"`
}

type DynamoDB struct {
	client *dynamodb.Client
	table  string
}

func NewDynamoDB(client *dynamodb.Client, table string) *DynamoDB {
	return &DynamoDB{client: client, table: table}
}

// Ping verifica se a tabela existe e está acessível.
func (r *DynamoDB) Ping(ctx context.Context) error {
	_, err := r.client.DescribeTable(ctx, &dynamodb.DescribeTableInput{TableName: &r.table})
	if err != nil {
		return fmt.Errorf("acessar tabela %s: %w", r.table, err)
	}
	return nil
}

// Save grava o evento e a trava do event_id na mesma transação: ou os dois são
// gravados, ou nenhum.
func (r *DynamoDB) Save(ctx context.Context, event model.Event) error {
	item, err := attributevalue.MarshalMap(eventItem{
		PK:          partitionKey(event.DeveloperID),
		SK:          sortKey(event),
		EventID:     event.EventID,
		DeveloperID: event.DeveloperID,
		Tool:        event.Tool,
		Quantity:    event.Quantity,
		CostUSD:     event.CostUSD,
		Timestamp:   event.Timestamp.UTC().Format(time.RFC3339Nano),
	})
	if err != nil {
		return fmt.Errorf("converter evento: %w", err)
	}
	lock := map[string]types.AttributeValue{
		"pk": &types.AttributeValueMemberS{Value: "EVENT#" + event.EventID},
		"sk": &types.AttributeValueMemberS{Value: "EVENT"},
	}

	_, err = r.client.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{
		TransactItems: []types.TransactWriteItem{
			{Put: &types.Put{
				TableName:           &r.table,
				Item:                lock,
				ConditionExpression: aws.String("attribute_not_exists(pk)"),
			}},
			{Put: &types.Put{TableName: &r.table, Item: item}},
		},
	})
	if isConditionFailed(err) {
		return model.ErrDuplicateEvent
	}
	if err != nil {
		return fmt.Errorf("gravar evento: %w", err)
	}
	return nil
}

// List devolve até limit eventos, do mais recente para o mais antigo.
func (r *DynamoDB) List(ctx context.Context, developerID string, limit int, token string) (model.EventPage, error) {
	input := &dynamodb.QueryInput{
		TableName:              &r.table,
		KeyConditionExpression: aws.String("pk = :pk"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":pk": &types.AttributeValueMemberS{Value: partitionKey(developerID)},
		},
		ScanIndexForward: aws.Bool(false),
		ConsistentRead:   aws.Bool(true),
		// Pede um item a mais para saber se existe próxima página.
		Limit: aws.Int32(int32(limit + 1)),
	}
	if token != "" {
		sk, err := decodeToken(developerID, token)
		if err != nil {
			return model.EventPage{}, model.ErrInvalidToken
		}
		input.ExclusiveStartKey = map[string]types.AttributeValue{
			"pk": &types.AttributeValueMemberS{Value: partitionKey(developerID)},
			"sk": &types.AttributeValueMemberS{Value: sk},
		}
	}

	output, err := r.client.Query(ctx, input)
	if err != nil {
		return model.EventPage{}, fmt.Errorf("listar eventos: %w", err)
	}
	events, err := toEvents(output.Items)
	if err != nil {
		return model.EventPage{}, err
	}

	page := model.EventPage{Items: events}
	if len(events) > limit {
		page.Items = events[:limit]
		page.NextToken = encodeToken(developerID, sortKey(page.Items[limit-1]))
	}
	return page, nil
}

// ListMonth devolve todos os eventos do mês. Como a sort key começa com a data,
// o mês é simplesmente um prefixo dela ("2026-12").
func (r *DynamoDB) ListMonth(ctx context.Context, developerID string, month time.Time) ([]model.Event, error) {
	paginator := dynamodb.NewQueryPaginator(r.client, &dynamodb.QueryInput{
		TableName:              &r.table,
		KeyConditionExpression: aws.String("pk = :pk AND begins_with(sk, :month)"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":pk":    &types.AttributeValueMemberS{Value: partitionKey(developerID)},
			":month": &types.AttributeValueMemberS{Value: month.Format("2006-01")},
		},
		ConsistentRead: aws.Bool(true),
	})

	var events []model.Event
	// Cada Query devolve no máximo 1 MB. Sem percorrer todas as páginas, o
	// resumo de quem usa muito sairia menor que o real.
	for paginator.HasMorePages() {
		output, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("listar eventos do mês: %w", err)
		}
		pageEvents, err := toEvents(output.Items)
		if err != nil {
			return nil, err
		}
		events = append(events, pageEvents...)
	}
	return events, nil
}

func partitionKey(developerID string) string {
	return "DEV#" + developerID
}

func sortKey(event model.Event) string {
	return event.Timestamp.UTC().Format(sortKeyTime) + "#" + event.EventID
}

func toEvents(items []map[string]types.AttributeValue) ([]model.Event, error) {
	var records []eventItem
	if err := attributevalue.UnmarshalListOfMaps(items, &records); err != nil {
		return nil, fmt.Errorf("ler itens do DynamoDB: %w", err)
	}
	events := make([]model.Event, len(records))
	for i, record := range records {
		timestamp, err := time.Parse(time.RFC3339Nano, record.Timestamp)
		if err != nil {
			return nil, fmt.Errorf("ler timestamp do evento %s: %w", record.EventID, err)
		}
		events[i] = model.Event{
			EventID:     record.EventID,
			DeveloperID: record.DeveloperID,
			Tool:        record.Tool,
			Quantity:    record.Quantity,
			CostUSD:     record.CostUSD,
			Timestamp:   timestamp,
		}
	}
	return events, nil
}

func isConditionFailed(err error) bool {
	var canceled *types.TransactionCanceledException
	if !errors.As(err, &canceled) {
		return false
	}
	for _, reason := range canceled.CancellationReasons {
		if aws.ToString(reason.Code) == "ConditionalCheckFailed" {
			return true
		}
	}
	return false
}

// O token guarda a pessoa e a sort key do último item entregue. O base64 deixa
// claro para o cliente que o valor é opaco e o torna seguro para usar na URL.
func encodeToken(developerID, sk string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(partitionKey(developerID) + "|" + sk))
}

// decodeToken recusa o token de outra pessoa: ele seria uma posição válida, mas
// faria a listagem pular eventos sem nenhum aviso.
func decodeToken(developerID, token string) (string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return "", err
	}
	sk, found := strings.CutPrefix(string(raw), partitionKey(developerID)+"|")
	if !found {
		return "", errors.New("token de outra pessoa ou em formato inesperado")
	}
	timestamp, _, _ := strings.Cut(sk, "#")
	if _, err := time.Parse(sortKeyTime, timestamp); err != nil {
		return "", err
	}
	return sk, nil
}
