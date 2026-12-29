# AI Usage Tracker

Registra eventos de consumo de ferramentas de IA (Devin, GitHub Copilot e Amazon Bedrock) e mostra quanto cada pessoa desenvolvedora está consumindo.

- **API:** Go, com `net/http` e AWS SDK v2
- **Banco:** DynamoDB, simulado pelo LocalStack
- **Tela:** Angular 22, servida por nginx

```mermaid
flowchart LR
  cli["curl / seed.sh"] --> api["API Go :8080"]
  nav["Navegador"] --> nginx["nginx + Angular :4200"] -->|/api| api
  api --> db[("DynamoDB (LocalStack) :4566")]
```

Os diagramas de componentes, gravação e consulta estão em [docs/arquitetura.md](docs/arquitetura.md).

## Como rodar

Pré-requisito: Docker com Compose v2. Os comandos desta seção funcionam no PowerShell, no Bash e no zsh.

```bash
docker compose up -d --wait
```

Só rode o seed depois que o comando acima terminar com sucesso, com a tabela criada e os serviços prontos. Ele carrega os dados de demonstração e roda dentro do contêiner do LocalStack, então não precisa de nada instalado no computador:

```bash
docker compose exec -e API_URL=http://api:8080 localstack bash /opt/seed.sh
```

Abra <http://localhost:4200> e consulte `dev-123`, `dev-456` ou `dev-789`.

Para acompanhar os logs, use `docker compose logs -f`. Para encerrar e apagar os dados, use `docker compose down -v`. O LocalStack não guarda os dados entre reinícios, então rode o seed de novo sempre que subir o ambiente.

As datas do seed são relativas ao momento em que ele roda. Assim o mês corrente sempre tem dados, exceto nas primeiras horas do mês.

## Uso da API

A especificação completa está em [docs/openapi.yaml](docs/openapi.yaml). Os exemplos abaixo usam a sintaxe do Bash e do zsh.

### 1. Criar um evento

```bash
# 201
curl -i -X POST http://localhost:8080/events -H 'Content-Type: application/json' -d '{
  "event_id": "8f14e45f-ceea-4c6a-a1b2-3d4e5f6a7b8c",
  "developer_id": "dev-123",
  "tool": "devin",
  "quantity": 12.5,
  "cost_usd": 28.13,
  "timestamp": "2026-12-15T10:30:00Z"
}'
```

### 2. Consultar o que foi gravado

```bash
# Eventos, do mais recente para o mais antigo
curl 'http://localhost:8080/developers/dev-123/events?limit=5'

# Resumo do mês
curl 'http://localhost:8080/developers/dev-123/summary?month=2026-12'
```

### 3. Ver as respostas de erro

```bash
# Evento inválido: 400 com todos os erros
curl -i -X POST http://localhost:8080/events -H 'Content-Type: application/json' \
  -d '{"tool": "chatgpt", "quantity": 0}'

# O mesmo event_id de novo: 409
curl -i -X POST http://localhost:8080/events -H 'Content-Type: application/json' -d '{
  "event_id": "8f14e45f-ceea-4c6a-a1b2-3d4e5f6a7b8c",
  "developer_id": "dev-123",
  "tool": "devin",
  "quantity": 1,
  "cost_usd": 1,
  "timestamp": "2026-12-15T10:30:00Z"
}'

# Mês inválido: 400
curl -i 'http://localhost:8080/developers/dev-123/summary?month=2026-13'

# Pessoa sem nenhum evento: 404
curl -i 'http://localhost:8080/developers/dev-000/summary?month=2026-12'
```

### 4. Conferir a saúde da API

```bash
# API e banco no ar: 200. Sem acesso ao DynamoDB: 503
curl -i http://localhost:8080/health
```

| Status | Quando |
|---|---|
| 400 | Evento ou parâmetro inválido (`limit`, `month`, `next_token`) |
| 404 | A pessoa não tem nenhum evento |
| 409 | O `event_id` já foi registrado |
| 413 | Corpo maior que 64 KB |
| 503 | `/health` sem acesso ao DynamoDB, ou banco demorando mais de 10 s |

Todos os erros da aplicação usam o mesmo formato: `{"errors": [{"field": "...", "message": "..."}]}`. O `field` só aparece quando o problema é de um campo específico.

Quando há mais eventos, a listagem devolve `next_token`. Envie esse valor em `?next_token=` para receber a página seguinte.

### Configuração da API

| Variável | Padrão | Uso |
|---|---|---|
| `PORT` | `8080` | Porta HTTP |
| `DYNAMODB_ENDPOINT` | vazio (AWS real) | Endereço do DynamoDB |
| `DYNAMODB_TABLE` | `usage-events` | Nome da tabela |
| `AWS_REGION`, `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY` | nenhum | Lidas pelo SDK da AWS |

## Publicar as imagens no Docker Hub

São duas imagens: `heitoraugusto/ai-usage-tracker-api:latest` e `heitoraugusto/ai-usage-tracker-frontend:latest`.

```bash
docker login
docker compose build
docker push heitoraugusto/ai-usage-tracker-api:latest
docker push heitoraugusto/ai-usage-tracker-frontend:latest
```

## Como testar

| O quê | Comando | Precisa de |
|---|---|---|
| API, testes unitários | `cd api && go test ./...` | Go 1.25+ |
| Tela | `cd frontend && npm ci && npm test -- --watch=false` | Node 24.15+ (ou 22.22.3+) |
| Repositório contra o DynamoDB do LocalStack | `make test-integration` | ambiente no ar, Go e make |
| Ponta a ponta pelo nginx | `make test-e2e` | Compose no ar, make, Bash, curl e jq |

Os comandos com `make` são para Linux, macOS ou WSL. Sem `DYNAMODB_TEST_ENDPOINT` definida, os testes de integração são pulados.

## Modelagem do DynamoDB

Uma tabela, com partition key `pk` e sort key `sk`, e dois tipos de item:

| Item | `pk` | `sk` |
|---|---|---|
| Evento | `DEV#dev-123` | `2026-12-15T10:30:00.000000000Z#<event_id>` |
| Trava | `EVENT#<event_id>` | `EVENT` |

Por que essas chaves:

- **Todos os eventos de uma pessoa ficam na mesma partição.** As duas consultas da API são sobre uma pessoa, então cada uma é um `Query`, sem `Scan` e sem índice secundário.
- **A sort key começa pela data.** O DynamoDB guarda os itens ordenados por ela, então listar do mais recente para o mais antigo é ler ao contrário (`ScanIndexForward=false`).
- **O mês é um prefixo da sort key.** O resumo usa `begins_with(sk, "2026-12")` e lê só os eventos daquele mês.
- **A data tem tamanho fixo e está sempre em UTC.** Sem isso, a ordem alfabética seria diferente da ordem cronológica.
- **O `event_id` no fim desempata** eventos da mesma pessoa no mesmo instante.

**Por que existe a trava.** A chave do evento contém a pessoa e a data. Se o mesmo `event_id` chegasse com outra data, a chave seria outra e o evento entraria duas vezes. A trava é um item cuja chave é só o `event_id`. Ela é gravada na mesma transação do evento, com a condição de ainda não existir. Se já existir, nada é gravado e a API responde 409. O custo é que cada evento gera duas escritas, em uma transação, que é mais cara que uma escrita simples.

## Organização do código

```
api/cmd/api            inicialização, configuração e encerramento
api/internal/handler   HTTP: rotas, leitura da requisição, status e logs
api/internal/service   regras: validação e cálculo do resumo
api/internal/repository  acesso ao DynamoDB
api/internal/model     tipos e erros usados pelas camadas
frontend/src/app/usage   chamadas à API e tipos
frontend/src/app/*       formulário, resumo e lista; app.ts controla os estados da tela
```

O `service` depende de uma interface, e não do DynamoDB. Por isso a validação e o resumo são testados sem banco.

## Decisões

- **Todos os erros de uma vez, inclusive de tipo.** Cada campo do JSON é convertido separadamente. Com a conversão direta para uma struct, o Go informaria só o primeiro campo de tipo errado.
- **Resumo calculado na consulta.** A API lê os eventos do mês e soma. É simples e sempre bate com os eventos gravados. O limite dessa escolha está na próxima seção.
- **Arredondamento em 6 casas, só no fim.** Tira o ruído do `float64` (0,1 + 0,2) sem perder custos menores que um centavo, comuns no Bedrock.
- **Pessoa conhecida sem uso no mês recebe 200 com zeros.** O 404 fica para quem não tem nenhum evento. São situações diferentes, e a tela mostra uma mensagem para cada uma.
- **As três ferramentas sempre aparecem no `by_tool`**, mesmo zeradas, para a tela não precisar tratar ausência.
- **Meses em UTC.** Um evento das 23h do dia 30/11 em São Paulo conta em dezembro. A tela indica que os horários são UTC.
- **Leitura consistente.** Um evento recém-gravado aparece na consulta seguinte.
- **Proxy em vez de CORS.** O nginx serve a tela e repassa `/api` para a API. O navegador enxerga uma origem só, e a API não precisa de configuração de CORS. No desenvolvimento, `proxy.conf.json` faz o mesmo papel com `npm start`.
- **LocalStack fixado na versão 4.14.0.** As imagens lançadas a partir de março de 2026 exigem conta e token.
- **Regras além do case:** `developer_id` com até 128 caracteres, só com letras ASCII (A–Z e a–z), números e os símbolos `.`, `_`, `@` e `-`, diferente de `.` e `..`; valores numéricos entre 0,000001 e 1e15 (o DynamoDB rejeita extremos, e o resumo tem 6 casas) e fuso obrigatório no `timestamp`.
- **Logs em JSON com `request_id`**, que também volta no cabeçalho `X-Request-ID`. Um erro relatado por alguém pode ser encontrado no log.

## Segurança

O ambiente deste repositório é só para desenvolvimento: usa HTTP nas portas pedidas pelo case (4200, 8080 e 4566), e elas só aceitam conexões do próprio computador.

**O que já existe:**

- **Portas fechadas para a rede.** O Compose publica tudo em `127.0.0.1`.
- **Entrada validada.** Todo campo é conferido, o corpo tem limite de 64 KB e cada requisição tem prazo de 10 s.
- **Erros sem detalhes internos.** A resposta traz uma mensagem genérica, e o detalhe fica só no log.
- **Cabeçalhos de proteção na tela.** Uma CSP restringe de onde a página carrega conteúdo, e o site não abre dentro de outro.
- **API sem root no contêiner.** Ela roda com o usuário `nobody`.
- **Nenhuma credencial real no repositório.** As chaves `test` do Compose só servem para o LocalStack.

**Como eu publicaria em produção** (nada disto está implementado):

- **HTTPS na porta 443 como única entrada.** Um balanceador recebe a conexão com TLS, e a porta 80 só redireciona para a 443.
- **8080 só na rede interna.** A API aceita conexões apenas do nginx, que continua servindo a tela e repassando `/api`.
- **Identidade por token.** A API confere quem está chamando. Cada pessoa vê só os próprios dados, e só sistemas autorizados gravam eventos.
- **Limite de requisições** por cliente, em um WAF ligado ao balanceador.
- **DynamoDB por HTTPS e com permissão mínima.** A API usa uma role do IAM que só acessa esta tabela, sem chave fixa. O tráfego fica na rede da AWS por um VPC endpoint.

O desenho está em [docs/arquitetura.md](docs/arquitetura.md#proposta-para-produção).

## Limitações e próximos passos

- **Resumo de quem usa muito.** O tempo cresce com o número de eventos do mês. O próximo passo seria manter um item de totais por pessoa e mês, somado na mesma transação da gravação.
- **Sem autenticação.** Qualquer um pode gravar e consultar qualquer pessoa. A proposta para produção está em [Segurança](#segurança).
- **Mede, mas não controla.** Não há cota nem visão do time, só a consulta de uma pessoa por vez. O próximo passo seria guardar um limite por pessoa e mês e mostrar quanto ainda resta. Quem cuida do time veria todos juntos, inclusive quem não usou nada. Para isso, faltam um cadastro de pessoas e outra forma de consulta, porque as chaves atuais só buscam por pessoa.
- **Mostra quanto se gastou, mas não se valeu a pena.** Com mais tempo, eu testaria modelos maiores e menores em tarefas que a empresa já resolveu, comparando acertos e custo com o resultado aprovado. O sistema passaria a guardar o modelo, o nível de esforço e o tipo de tarefa, e sugeriria a opção mais barata que comprovadamente dá conta. A pessoa continuaria livre para escolher, e sem dados suficientes não haveria sugestão.
- **Travas não expiram.** Elas ficam na tabela para sempre. Um TTL resolveria, se for aceitável permitir a repetição de um `event_id` muito antigo.
- **Mesmo `event_id` em requisições simultâneas.** Na AWS real, o DynamoDB pode cancelar uma delas por conflito, e a API responderia 500. Nada é duplicado, e uma nova tentativa recebe a resposta certa, mas o ideal seria a API tentar de novo sozinha.
- **Primeiro evento durante a consulta.** O resumo faz duas leituras quando o mês está vazio. Se o primeiro evento de alguém chegar entre elas, a resposta sai zerada, e a consulta seguinte já vem certa.
- **Rota inexistente e método errado** respondem 404 e 405 em texto, pelo roteador do Go, e não no formato de erro da API.
- **Valores em `float64`.** Suficiente para acompanhar consumo. Para cobrança, eu usaria um tipo decimal.
- **Seletor de mês.** Alguns navegadores não têm o seletor nativo e mostram um campo de texto (AAAA-MM).
- **"Próxima página" na listagem.** Com mais tempo, eu trocaria o "Carregar mais" por uma navegação por páginas, com "Próxima página".

## Como usei IA

Usei o Claude (Claude Code) neste projeto. A partir do enunciado do case, ele propôs a arquitetura e a modelagem do DynamoDB e escreveu a primeira versão do código, dos testes, da configuração do Docker e deste README. Ele também executou os testes, subiu o ambiente com `docker compose` e conferiu a tela em um navegador automatizado.

O Codex (OpenAI) teve dois papéis:

- **Revisor.** Leu o código e apontou problemas. O Claude conferiu cada um e corrigiu os que procediam. Os principais foram: uma data extrema que quebrava a listagem de uma pessoa, um `next_token` aceito na consulta de outra pessoa e a tela sem conexão depois de recriar só a API.
- **Autor dos ajustes finais.** Escreveu as mudanças dos commits `0af1b50` e `683f3bc`, como os caracteres aceitos no `developer_id`, o teste do prazo de 10 s, os cabeçalhos de segurança, o teste de ponta a ponta e o foco do teclado no "Carregar mais". O Claude revisou e testou.

Também foram usadas ferramentas de verificação, que não fazem parte do projeto: Schemathesis (requisições geradas a partir do OpenAPI), OWASP ZAP (ataques simulados), Semgrep e Gitleaks.

### A minha parte

**Começo**

Para iniciar, deleguei ao Claude a função de ler os requisitos e o escopo do projeto, junto com o contexto, as skills e os plugins que já uso em outros projetos pessoais, de segurança e de outros tipos.

Go, Angular e DynamoDB foram tecnologias novas pra mim. O Docker, por outro lado, eu já tinha usado em um Raspberry Pi e no WSL.

No começo optei por não fazer alterações: pedi toda a arquitetura do software e deixei o Claude seguir desenvolvendo, para depois eu revisar.

Utilizei também o Codex para revisar esse desenvolvimento, entrando como um segundo conselheiro.

**Revisão**

Testei a tela fazendo consultas, com pessoa que não existe, mês que não existe e o "Carregar mais" no final da consulta, e fui confrontando o resultado com o que o case pedia.

**O que pedi para mudar**

O comando sugerido pelo Claude, o `docker compose up`, usava `--build` e gerava as imagens toda vez que a aplicação subia. Passei a gerar as imagens no meu computador, publiquei no Docker Hub (API e tela) e deixei disponível para a aplicação usar, reservando o build só para quando for necessário.

Na primeira versão, feita com o Claude, as portas ficavam abertas para a rede, inclusive a 8080 da API, que não tem login. Na revisão do Codex isso foi ajustado, e agora elas só aceitam conexões do meu próprio computador.

**O que aprendi**

Pude ver com mais clareza o papel do front, do backend e do banco de dados, e entendi como uma API se liga ao banco e à tela.

Comecei a refazer a API do zero, passo a passo, auxiliado pelo Claude.

O Docker foi outro ponto legal: vi o multi-stage rodando na prática, e é impressionante fazer o build em uma imagem maior e entregar uma imagem minúscula.

**Com mais tempo**

Além de medir o consumo das IAs, eu iria pelo caminho de gerir os créditos, por exemplo repassando a cota de quem está de férias para quem vai continuar trabalhando.

E sugeriria, sem obrigar, um modelo menor e mais barato quando os gabaritos dos testes, com tarefas já resolvidas, mostrassem que ele dá conta.

Em um orquestrador que tentei em casa, os modelos menores erravam muito quando usados em tudo; só compensavam nas funções em que já tinham histórico de acerto.
