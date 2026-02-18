# Koda API Gateway

Gateway HTTP multi-tenant em Go com proxy reverso, balanceamento de carga, autenticação por API Key, rate limiting e métricas Prometheus.

---

## Visão geral

O **Koda** é um API Gateway que:

- **Multi-tenant**: cada cliente (tenant) tem suas próprias API Keys e rotas para backends
- **Proxy reverso**: encaminha requisições para serviços de backend configurados por rota
- **Load balancing**: distribui tráfego entre múltiplos targets (Round Robin) com circuit breaker
- **Retry**: em respostas 5xx, tenta o próximo target automaticamente
- **Observabilidade**: métricas Prometheus em `/metrics` e logging de requisições

---

## Arquitetura

```
                    ┌─────────────────────────────────────────┐
                    │              Koda Gateway (:8080)       │
                    │                                         │
  Cliente ─────────►│  Rate Limit → Timeout → API Key Auth   │
                    │       → Metrics → Logging → Proxy       │
                    │                                         │
                    │  Registry (tenants) → Rotas por tenant  │
                    │  LoadBalancer (por rota) → Backends     │
                    └──────────────────┬──────────────────────┘
                                       │
              ┌────────────────────────┼────────────────────────┐
              │                        │                        │
              ▼                        ▼                        ▼
     [Backend A :9001]         [Backend B :9002]         [Backend C :9101]
     (ex: payments)            (ex: payments)            (ex: orders)
```

### Fluxo de uma requisição

1. **Rate limit** — limita requisições por IP (janela configurável)
2. **Timeout** — cancela requisições após 5s (configurável)
3. **API Key Auth** — valida `X-API-Key`, identifica o tenant e coloca no context
4. **Metrics** — incrementa contadores e histogramas Prometheus
5. **Logging** — registra método, path e duração
6. **Handler** — busca rota do tenant para o path e chama o **Proxy**
7. **Proxy** — usa o **LoadBalancer** para escolher um target, faz retry em 5xx

---

## Estrutura do projeto

```
koda/
├── cmd/
│   ├── gateway/
│   │   └── main.go          # Entrada do gateway (registro de tenants, middleware, servidor)
│   └── script/
│       ├── test-A/
│       │   └── main.go      # Serviço de exemplo (payments) na porta 9001
│       └── test-B/
│           └── main.go      # Serviço de exemplo (payments) na porta 9002
├── internal/
│   ├── middleware/
│   │   ├── middleware.go    # Chain de middlewares
│   │   ├── auth.go          # Autenticação por X-API-Key e tenant
│   │   ├── logging.go       # Log de requisições
│   │   ├── metrics.go       # Prometheus (contador + duração)
│   │   ├── ratelimit.go     # Rate limit por IP
│   │   └── timeout.go       # Timeout por requisição
│   ├── proxy/
│   │   ├── proxy.go         # Reverse proxy com retry em 5xx
│   │   └── loadbalancer.go  # Round Robin + circuit breaker + health check
│   ├── router/
│   │   ├── router.go        # Router com prefix match (não usado no fluxo atual)
│   │   └── route.go         # Definição de rota
│   └── service/
│       └── registry.go      # Registry multi-tenant (API Keys → Tenant → Rotas)
├── go.mod
└── README.md
```

---

## Componentes principais

### 1. Registry (`internal/service/registry.go`)

- **Tenant**: nome, lista de API Keys, mapa `path → []targets`, rate limit (opcional).
- **Registry**: armazena tenants; `GetTenant(apiKey)` devolve o tenant dono da chave.
- O gateway usa o registry no middleware de auth e no handler para resolver rotas por tenant.

### 2. Proxy (`internal/proxy/proxy.go`)

- **Reverse proxy** por target (cache de `httputil.ReverseProxy` por host).
- **responseRecorder**: intercepta resposta para ler status; só faz commit se não for 5xx (permite retry).
- **Forward(targets, loadBalancer, w, r)**: em loop, pega próximo target do LB, chama o proxy; se status ≥ 500, marca falha e tenta o próximo; se sucesso, faz commit e retorna.

### 3. Load Balancer (`internal/proxy/loadbalancer.go`)

- **Round Robin** entre targets saudáveis.
- **Circuit breaker**: após 3 falhas consecutivas o target é marcado unhealthy; após 10s tenta reativar.
- **Health check** em goroutine a cada 5s (GET no target); atualiza estado healthy/unhealthy.
- **MarkFail** / **MarkSuccess** usados pelo proxy para feedback.

### 4. Middlewares (`internal/middleware/`)

| Middleware   | Função |
|-------------|--------|
| **Chain**   | Aplica uma sequência de middlewares (ordem: último na lista = mais externo). |
| **APIKeyAuth** | Lê `X-API-Key`, consulta registry, coloca `tenant` no context; 401 se inválido. |
| **Logging** | Log de método, path e duração. |
| **Metrics** | `gateway_requests_total` e `gateway_request_duration_seconds` por path. |
| **Timeout** | `http.TimeoutHandler` (ex.: 5s). |
| **RateLimiter** | Por IP; janela e limite configuráveis; 429 quando excedido. |

---

## Como rodar

### Pré-requisitos

- Go 1.25+

### Gateway

```bash
go run cmd/gateway/main.go
```

O gateway sobe em **http://localhost:8080**.

### Backends de exemplo (opcional)

Em terminais separados:

```bash
# Serviço de pagamentos A (porta 9001)
go run cmd/script/test-A/main.go

# Serviço de pagamentos B (porta 9002)
go run cmd/script/test-B/main.go
```

### Exemplo de requisição

- **Cliente A** (payments): API Key `123456`, rota `/payments` → `localhost:9001`, `localhost:9002`
- **Cliente B** (orders): API Key `abcdef`, rota `/orders` → `localhost:9101`, `localhost:9102`

```bash
# Pagamentos (Cliente A)
curl -H "X-API-Key: 123456" http://localhost:8080/payments

# Orders (Cliente B) — precisa de backends em 9101/9102
curl -H "X-API-Key: abcdef" http://localhost:8080/orders
```

### Métricas Prometheus

```bash
curl http://localhost:8080/metrics
```

A rota `/metrics` não passa pela autenticação.

---

## Configuração atual (em código)

No `cmd/gateway/main.go` os tenants são registrados assim:

| Tenant   | API Key  | Rota       | Targets                          | Rate limit (referência) |
|----------|----------|------------|-----------------------------------|--------------------------|
| ClienteA | `123456` | `/payments`| http://localhost:9001, :9002     | 100                      |
| ClienteB | `abcdef` | `/orders`  | http://localhost:9101, :9102     | 50                       |

O rate limit global do gateway está em 100 req/min; por-tenant pode ser evoluído usando `tenant.RateLimit`.

---

## Dependências

- **Prometheus client** (`github.com/prometheus/client_golang`): métricas e handler `/metrics`.

Demais dependências são indiretas (prometheus/common, procfs, etc.).

---

## Resumo técnico

| Recurso            | Implementação |
|--------------------|----------------|
| Multi-tenant       | Registry + API Key → Tenant → Rotas por path |
| Proxy              | `httputil.ReverseProxy` por target, retry em 5xx |
| Load balancing     | Round Robin + circuit breaker (3 falhas / 10s reset) |
| Health check       | GET periódico (5s) nos targets |
| Auth               | Header `X-API-Key` obrigatório (exceto `/metrics`) |
| Rate limit         | Por IP, janela e limite configuráveis |
| Timeout            | 5s por requisição |
| Observabilidade    | Prometheus + logs de requisição |

O pacote `internal/router` (Router + Route com prefix match) existe mas não é usado no fluxo atual; o roteamento é feito por tenant + path no handler principal do gateway.
