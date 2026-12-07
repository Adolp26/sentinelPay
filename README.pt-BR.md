# SentinelPay

[English](README.md) | **Português**

> Plataforma de estudo para detecção de fraude em pagamentos. Cada tentativa recebe **APPROVE**, **REVIEW** ou **DECLINE** em tempo real, com os motivos. Casos suspeitos são investigados depois, com apoio de IA e revisão humana.

> Este README descreve o **sistema completo**. O que já existe está em [Situação atual](#situação-atual). Não há dinheiro, bancos ou cartões reais.

## Objetivos

1. **Evitar cobranças duplicadas.** Um pedido reenviado nunca pode criar um segundo pagamento.
2. **Decidir em tempo real.** Todo pagamento recebe APPROVE, REVIEW ou DECLINE enquanto o cliente espera.
3. **Explicar cada decisão.** Cada resultado traz os motivos que o justificam.
4. **Manter uma trilha de auditoria.** As decisões são gravadas com as versões das regras e do modelo usadas.
5. **Detectar redes de fraude.** Relacionar contas, dispositivos, cartões e IPs para encontrar ações coordenadas.
6. **Apoiar a investigação humana.** Casos suspeitos chegam aos analistas, com relatórios apoiados por IA.
7. **Aprender com os resultados.** O retorno dos analistas melhora as decisões futuras.
8. **Ser observável e resiliente.** O sistema pode ser monitorado, e a falha de um componente não interrompe os pagamentos.

## Como rodar

Requisitos: a versão de Go indicada no `go.mod`, Docker, `make` e [goose](https://github.com/pressly/goose). O [sqlc](https://sqlc.dev) só é necessário ao alterar consultas.

```bash
cp .env.example .env
make up            # sobe o PostgreSQL
make migrate-up    # cria as tabelas
make run           # inicia a API na porta 8080
```

Criar um pagamento de R$ 25,00 (o valor é enviado em centavos):

```bash
curl -i -X POST localhost:8080/v1/payments   -H "Content-Type: application/json"   -H "Idempotency-Key: pedido-1"   -d '{"merchant_id":"m1","customer_id":"c1","amount":2500,"currency":"BRL"}'
```

| Comando | Função |
|---|---|
| `make test` | Testes, com detector de corrida (exige compilador C) |
| `make check` | Formatação, vet e testes |
| `make sqlc` | Gera o código das consultas |
| `make migrate-status` | Mostra as migrations aplicadas |

## Visão geral

```mermaid
flowchart TB
    M[Loja / Simulador] -->|HTTP| API[Payment API]

    subgraph sync [Caminho crítico: o cliente espera]
        API --> RISK[Risk Engine]
        RISK --> FEAT[Features]
        FEAT --> REDIS[(Redis)]
        RISK --> RULES[Rules Engine]
        RISK -->|HTTP| ML[Serviço de ML - Python]
        RULES --> POLICY[Decision Policy]
        ML --> POLICY
        POLICY --> REC[Decision Recorder]
    end

    REC -->|mesma transação| PG[(PostgreSQL + outbox)]
    REC -->|após o commit| API

    subgraph async [Caminho assíncrono: depois da resposta]
        PG --> PUB[Outbox Publisher]
        PUB --> BUS[(Kafka / Redpanda)]
        BUS --> WORKER[Workers]
        WORKER --> GRAPH[Fraud Graph]
        WORKER --> CASES[Case Management]
        GRAPH -->|sinais| CASES
        CASES --> AI[AI Investigation]
        AI --> HUMAN[Analista]
        CASES --> HUMAN
    end

    HUMAN -->|feedback| DATA[Dataset]
    DATA -->|novo treino controlado| ML
```

**A ideia central:** decidir rápido e investigar com calma. A investigação nunca altera uma decisão já respondida.

## Módulos

### Payment API
- Valida o pedido e garante a idempotência
- Entrada: HTTP
- Saída: pagamento, decisão e motivos

### Risk Engine
- Coordena features, regras, modelo e política
- Entrada: pagamento
- Saída: decisão

### Features
- Resume o comportamento: médias, contadores e dispositivos conhecidos
- Armazenamento: Redis

### Rules Engine
- Executa regras puras, que não buscam dados
- Saída: lista de motivos com peso

### Serviço de ML
- Recebe features e devolve um score
- Roda em Python, separado da API
- Se cair, a decisão segue com as regras e a política de fallback

### Eventos e Outbox
- Publica o que aconteceu, sem perder eventos
- A entrega pode se repetir, então os consumidores são idempotentes

### Fraud Graph
- Encontra relações suspeitas entre entidades
- Saída: sinais, nunca provas

### Case Management
- Organiza a investigação e o feedback do analista

### AI Investigation
- Resume evidências e gera relatórios verificáveis
- Não aprova, não recusa e não altera decisões

### Observabilidade e Segurança
- Atravessam todos os módulos

## Como os módulos se comunicam

| De | Para | Meio | Se falhar |
|---|---|---|---|
| Loja | Payment API | HTTP | Repete com a mesma chave |
| Payment API | Risk Engine | Chamada em Go | Responde erro |
| Risk Engine | Redis | Rede | Fallback com menos features |
| Risk Engine | Serviço de ML | HTTP com prazo | Regras + fallback |
| Risk Engine | PostgreSQL | SQL em transação | Não confirma a decisão |
| Outbox | Kafka | Publicação | Evento espera na outbox |
| Kafka | Workers | Consumo de eventos | Retry e fila de falhas |
| Casos | IA | Processamento assíncrono | O analista segue sem relatório |

Os fallbacks são propostas; as decisões finais ainda serão tomadas.

## Fluxo de um pagamento

```mermaid
sequenceDiagram
    participant L as Loja
    participant A as Payment API
    participant R as Risk Engine
    participant F as Redis
    participant M as ML
    participant D as PostgreSQL

    L->>A: POST /v1/payments + Idempotency-Key
    A->>A: valida o pedido
    A->>R: avalia
    R->>F: busca features
    R->>R: executa regras
    R->>M: pede o score
    R->>R: aplica a política
    R->>D: chave + pagamento + decisão + outbox
    D-->>R: commit
    R-->>A: decisão e motivos
    A-->>L: APPROVE / REVIEW / DECLINE
    R->>F: atualiza features
```

> A posição exata da checagem de replay e da atualização das features será definida ao integrar a Fase 2.

## Idempotência

```mermaid
flowchart TD
    A[Chega um pedido] --> B{Chave válida?}
    B -->|não| E400[400]
    B -->|sim| C{JSON legível?}
    C -->|não| E400
    C -->|sim| V{Dados válidos?}
    V -->|não| E422[422]
    V -->|sim| K{Chave já usada pela loja?}
    K -->|não| N[Grava chave e pagamento juntos: 201]
    K -->|sim, mesmo conteúdo| R[Devolve o original]
    K -->|sim, outro conteúdo| E409[409]
```

## Como a decisão é tomada

```mermaid
flowchart LR
    P[Pagamento] --> I[RiskInput]
    F[Features] --> I
    I --> R1[HIGH_AMOUNT]
    I --> R2[HIGH_VELOCITY]
    I --> R3[NEW_DEVICE]
    I --> ML[Score do modelo]
    R1 --> S[Pontuação de 0 a 1]
    R2 --> S
    R3 --> S
    ML --> S
    S --> D{Política}
    D -->|baixa| AP[APPROVE]
    D -->|média| RE[REVIEW]
    D -->|alta| DE[DECLINE]
```

- Limites iniciais: **0.30** e **0.75**, configuráveis e ainda não calibrados
- A pontuação combina os pesos das regras como probabilidades independentes (noisy-OR): `score = 1 - (1 - p1) * (1 - p2) * ...`. Cada sinal aumenta a pontuação, mas menos que o anterior

## Ciclo de um caso

```mermaid
stateDiagram-v2
    [*] --> OPEN
    OPEN --> INVESTIGATING
    INVESTIGATING --> WAITING_FOR_REVIEW
    WAITING_FOR_REVIEW --> CONFIRMED_FRAUD
    WAITING_FOR_REVIEW --> FALSE_POSITIVE
    CONFIRMED_FRAUD --> CLOSED
    FALSE_POSITIVE --> CLOSED
```

## Dados principais

```mermaid
erDiagram
    PAYMENT ||--o{ IDEMPOTENCY_KEY : "identificado por"
    PAYMENT ||--o{ RISK_DECISION : "recebe"
    PAYMENT ||--o{ FRAUD_SIGNAL : "gera"
    PAYMENT ||--o{ FRAUD_CASE : "pode abrir"
    MODEL_VERSION |o--o{ RISK_DECISION : "avalia"
```

Hoje existem `payments` e `idempotency_keys`.

## Casos de uso

| Situação | Sinais | Resultado esperado |
|---|---|---|
| Compra comum | Nenhum | APPROVE |
| Valor acima do hábito | HIGH_AMOUNT | REVIEW |
| Rajada em aparelho novo, com valor alto | As três regras | DECLINE |
| Reenvio após falha de rede | Mesma chave | Pagamento original |
| Várias contas no mesmo aparelho | Grafo | Caso para análise |
| Modelo fora do ar | Falha do ML | Regras + fallback |

## Organização do código

**Hoje:**
```
cmd/api/                 entrada do programa e middlewares
internal/config/         configuração
internal/payment/        pagamento: HTTP, regras de negócio e repositório
internal/payment/paymentdb/  código gerado pelo sqlc
internal/platform/       banco e respostas HTTP
internal/risk/           regras, motor de regras e política de decisão
migrations/              evolução do banco
```

**Com as próximas fases:**
```
cmd/risk-worker, event-worker, admin-api
internal/fraud, cases, investigation, events, model, observability
ml/    treino e serviço de inferência
ai/    prompts, busca e avaliação
```

## Tecnologias

| Parte | Tecnologia | Fase |
|---|---|---|
| API e motor | Go, `net/http` | 1 |
| Banco | PostgreSQL, pgx, sqlc, goose | 1 |
| Features | Redis | 2 |
| Modelo | Python, XGBoost | 3 |
| Eventos | Redpanda / Kafka | 4 |
| Busca para IA | pgvector | 7 |
| Observabilidade | OpenTelemetry, Prometheus, Grafana | 8 |

## Roadmap

```mermaid
flowchart LR
    F1[1 Fundação] --> F2[2 Risco] --> F3[3 ML] --> F4[4 Eventos] --> F5[5 Grafo]
    F5 --> F6[6 Casos] --> F7[7 IA] --> F8[8 Observabilidade] --> F9[9 Interface]
```

## Situação atual

*Em 7 de dezembro de 2026.*

**Pronto**
- [x] API com `POST /v1/payments` e `GET /v1/payments/{id}`
- [x] Validação e idempotência com teste de concorrência
- [x] PostgreSQL, migrations e sqlc
- [x] `/health` e `/ready`
- [x] Regras `HIGH_AMOUNT`, `HIGH_VELOCITY` e `NEW_DEVICE`
- [x] Motor de regras e política de decisão, testados em memória

**Em andamento**
- [ ] Ligar o motor de risco à API de pagamentos

**Ainda não existe**
- [ ] Decisão de risco na API
- [ ] Redis, ML, eventos, grafo, casos e IA
- [ ] Autenticação das lojas
- [ ] Interface

## Fora do escopo

- Movimentar dinheiro ou falar com bancos
- Guardar número de cartão ou CVV
- Kubernetes e um microsserviço por função
- Afirmar eficácia contra fraudes reais usando dados sintéticos
