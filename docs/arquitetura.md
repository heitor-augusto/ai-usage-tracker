# Arquitetura

## Visão geral

```mermaid
flowchart LR
  user["Navegador"]
  cli["curl / seed.sh"]

  subgraph compose["docker compose"]
    direction LR
    subgraph front["frontend :4200"]
      nginx["nginx<br/>serve o Angular<br/>e repassa /api"]
    end
    subgraph api["API Go :8080"]
      direction LR
      handler["handler<br/>rotas, status HTTP, logs"]
      service["service<br/>validação e resumo"]
      repository["repository<br/>acesso ao banco"]
      handler --> service --> repository
    end
    subgraph ls["LocalStack :4566"]
      dynamo[("DynamoDB<br/>usage-events")]
      init["init-aws.sh<br/>cria a tabela ao subir"]
      init -.-> dynamo
    end
  end

  user --> nginx -->|"consultas"| handler
  cli -->|"POST /events"| handler
  repository --> dynamo
```

## Gravação de um evento

```mermaid
sequenceDiagram
  participant C as Cliente
  participant H as handler
  participant S as service
  participant R as repository
  participant D as DynamoDB

  C->>H: POST /events
  H->>S: Register
  S->>S: valida todos os campos
  alt evento inválido
    S-->>H: lista de erros
    H-->>C: 400 com todos os erros
  else evento válido
    S->>R: Save
    R->>D: transação: trava do event_id + evento
    alt event_id já existe
      D-->>R: condição falhou, nada é gravado
      R-->>H: evento duplicado
      H-->>C: 409
    else event_id novo
      D-->>R: ok
      R-->>H: ok
      H-->>C: 201
    end
  end
```

## Consulta da tela

```mermaid
sequenceDiagram
  participant T as Tela Angular
  participant N as nginx
  participant A as API Go
  participant D as DynamoDB

  par resumo do mês
    T->>N: GET /api/developers/dev-123/summary?month=2026-12
    N->>A: GET /developers/dev-123/summary?month=2026-12
    A->>D: Query: eventos de dev-123 em 2026-12
    D-->>A: eventos do mês
    A->>A: soma por ferramenta e no total
    A-->>T: resumo
  and eventos recentes
    T->>N: GET /api/developers/dev-123/events?limit=10
    N->>A: GET /developers/dev-123/events?limit=10
    A->>D: Query: eventos de dev-123, do mais recente
    D-->>A: eventos
    A-->>T: eventos e next_token
  end
```

## Proposta para produção

Este desenho é uma proposta e não está implementado. A única entrada pública é a porta 443, com HTTPS. A 8080 existe só na rede interna.

![Proposta para produção: a entrada é só por HTTPS na porta 443, em um balanceador com WAF. O nginx e a API rodam em uma rede privada, e a API acessa o DynamoDB, o login e o CloudWatch.](arquitetura-producao.png)

- **Login:** quem usa a tela e os sistemas que enviam eventos recebem um token do provedor de identidade. A API confere esse token em cada requisição.
- **Onde roda:** nginx e API em contêineres no ECS Fargate, em duas zonas, para continuar no ar se uma delas falhar.
- **Monitoramento:** os logs em JSON que a API já gera, com `request_id`, iriam para o CloudWatch, junto com as métricas.
- **Alternativa:** servir a tela pelo S3 com CloudFront e mandar `/api` direto para a API. Isso dispensa o nginx, mas muda mais o que já existe.

O que já está implementado e o que falta está em [Segurança](../README.md#segurança), no README.

As chaves da tabela e os motivos de cada decisão estão no [README](../README.md#modelagem-do-dynamodb).
