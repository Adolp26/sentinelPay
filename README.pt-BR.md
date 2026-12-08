# SentinelPay

[English](README.md) | **Português**

Um backend de detecção de fraude em pagamentos, escrito em Go como projeto de estudo. Cada tentativa de pagamento deve receber **APPROVE**, **REVIEW** ou **DECLINE** em tempo real, com os motivos da decisão.

**Situação:** a API de pagamentos, a idempotência e o motor de risco baseado em regras estão implementados e testados. Ligar o motor à API é a etapa atual. Não há dinheiro, bancos ou cartões reais.

## Como rodar

Requisitos: a versão de Go indicada no `go.mod`, Docker, `make` e [goose](https://github.com/pressly/goose). O [sqlc](https://sqlc.dev) só é necessário ao alterar consultas.

```bash
cp .env.example .env
make up            # sobe o PostgreSQL
make migrate-up    # cria as tabelas
make run           # inicia a API na porta 8080
```

## O que funciona hoje

Criar um pagamento de R$ 25,00. O valor é enviado em centavos, e toda requisição leva uma chave de idempotência:

```bash
curl -i -X POST localhost:8080/v1/payments -H "Content-Type: application/json" -H "Idempotency-Key: pedido-1" -d '{"merchant_id":"m1","customer_id":"c1","amount":2500,"currency":"BRL"}'
```

```json
{"id":"b3facee5-...","merchant_id":"m1","customer_id":"c1","amount":2500,"currency":"BRL","status":"pending","created_at":"2026-11-29T13:29:28-03:00"}
```

Reenviar o mesmo pedido devolve **o mesmo pagamento**, com o header `Idempotent-Replayed: true`.

| Endpoint | Função |
|---|---|
| `POST /v1/payments` | Cria um pagamento, de forma idempotente |
| `GET /v1/payments/{id}` | Consulta um pagamento |
| `GET /health` | O processo está vivo |
| `GET /ready` | O banco responde |

| Status | Significado |
|---|---|
| 201 | Criado, ou repetido com a mesma chave e o mesmo corpo |
| 400 | Chave ausente ou JSON ilegível |
| 409 | Chave já usada com outro corpo |
| 422 | Dados inválidos, listando cada campo com problema |

O motor de risco (`internal/risk`) avalia três regras (`HIGH_AMOUNT`, `HIGH_VELOCITY`, `NEW_DEVICE`) e transforma os motivos numa pontuação e numa decisão. Hoje ele roda nos testes; a próxima etapa o liga à API.

## Decisões de engenharia

**Idempotência garantida pelo banco.** Conferir "essa chave existe?" antes de inserir falha quando duas novas tentativas chegam juntas. A chave primária `(merchant_id, key)` deixa só uma inserção vencer, e o Postgres faz a outra esperar e devolver o pagamento original. Um teste dispara 10 requisições simultâneas com a mesma chave e confere que existe um único pagamento.

**Chave e pagamento na mesma transação.** A chave é inserida primeiro, porque funciona como trava, e aponta para um pagamento que ainda não existe. Uma chave estrangeira `DEFERRABLE INITIALLY DEFERRED` só é conferida no commit, então as duas linhas passam a existir juntas, ou nenhuma.

**Dinheiro em inteiros.** Os valores são centavos em `BIGINT`. Números de ponto flutuante não representam valores como 0,1 com exatidão, e um centavo errado é um bug real em pagamentos. Moedas não aceitas, valores decimais e tipos JSON errados são recusados com 422, indicando o campo.

**Regras puras atrás de uma interface.** As regras recebem as features prontas e nunca buscam dados, então cada uma é testada sem banco. O motor depende só da interface `Rule`: acrescentar uma regra nunca o altera, e os testes trocam as regras reais por falsas.

**Pontuação noisy-OR.** Somar os pesos infla sinais fracos; usar o maior ignora combinações. Os pesos são combinados como probabilidades independentes, e cada sinal a mais aumenta a pontuação menos que o anterior. Um teste de cenário mostrou depois que um aparelho novo, sozinho, atingia o limite de revisão e mandaria toda primeira compra para um analista; o peso dele foi reduzido. Ver a [ADR-007](docs/adr/007-rule-scoring.md).

## Arquitetura

```mermaid
flowchart LR
    C[Loja] -->|HTTP| API[Payment API]
    API --> PG[(PostgreSQL)]
    API -.-> RISK[Motor de risco]
    RISK --> RULES[Regras]
    RISK --> POL[Política de decisão]
    RISK -.-> REDIS[(Features no Redis)]
    PG -.-> ASYNC[Eventos, grafo, casos, IA]

    classDef planned stroke-dasharray: 5 5
    class REDIS,ASYNC planned
```

Linhas contínuas estão implementadas; tracejadas são planejadas. A ideia central é **decidir rápido e investigar depois**: o caminho da decisão continua rápido e determinístico, enquanto o grafo de fraude e a investigação com IA rodam de forma assíncrona e nunca alteram uma decisão já respondida. O desenho completo está em [docs/architecture.md](docs/architecture.md), em inglês.

```
cmd/api/                     entrada, middleware, desligamento gracioso
internal/payment/            handler HTTP, validação, repositório
internal/payment/paymentdb/  código gerado pelo sqlc
internal/risk/               regras, motor de regras, política de decisão
internal/platform/           pool do banco, respostas JSON
migrations/                  migrations do goose
docs/                        arquitetura e registros de decisão
```

## Testes

```bash
make test                       # tudo, com detector de corrida (exige compilador C)
go test ./internal/risk -v      # só o motor de risco, sem banco
```

- **Unitários:** validação, cada regra nas fronteiras, o motor com regras falsas e os limites da política.
- **HTTP:** cada status, a repetição e a garantia de que um pedido inválido não consome a chave.
- **Integração:** o repositório contra um PostgreSQL real, incluindo o teste de idempotência com 10 goroutines.
- **Cenários:** regras, motor e política reais juntos, conferindo a decisão para clientes realistas.

## Roadmap

1. **Fundação:** API de pagamentos, idempotência, PostgreSQL. Pronta.
2. **Motor de risco:** regras, pontuação e decisão. Em andamento: faltam as features no Redis e a ligação com a API.
3. **Machine learning:** uma pontuação XGBoost combinada com as regras.
4. **Eventos:** outbox transacional e consumidores no Redpanda.
5. **Grafo de fraude:** contas ligadas por aparelho, cartão ou IP.
6. **Gestão de casos:** revisão e retorno dos analistas.
7. **Investigação com IA:** relatórios baseados em evidências, fora do caminho da decisão.
8. **Observabilidade:** OpenTelemetry, Prometheus, Grafana.
9. **Interface:** um painel de demonstração.


