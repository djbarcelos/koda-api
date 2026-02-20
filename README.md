# Koda API Gateway

Gateway HTTP multi-tenant em Go com proxy reverso, balanceamento de carga, autenticação por API Key, rate limiting e métricas Prometheus.

---

## Visão geral

O **Koda** é um API Gateway em Go, inspirado no Kong, que oferece:

- **Multi-tenant**: tenants configurados via arquivo JSON; cada um com API Keys e rotas para backends
- **Proxy reverso**: encaminha requisições para os targets configurados por rota
- **Load balancing**: Round Robin entre targets com circuit breaker e health check
- **Retry**: em respostas 5xx, tenta o próximo target automaticamente
- **Rate limit**: por tenant (com API Key) ou por IP (rotas públicas), no estilo Kong
- **Observabilidade**: métricas Prometheus em `/metrics` e logging de requisições

---

## Arquitetura

```
                    ┌─────────────────────────────────────────────────┐
                    │              Koda Gateway (:8080)                 │
                    │                                                  │
  Cliente ─────────►│  Timeout → Auth → RateLimit → Metrics → Logging  │
                    │       → Pipeline (InitContext → ResolveRoute → Proxy) │
                    │                                                  │
                    │  Tenants (JSON) → Registry → Rotas por tenant    │
                    │  LoadBalancer (por rota) → Backends              │
                    └──────────────────────┬───────────────────────────┘
                                           │
              ┌────────────────────────────┼────────────────────────────┐
              │                            │                            │
              ▼                            ▼                            ▼
     [Backend A :9001]             [Backend B :9002]             (outros)
     (ex: payments, Basic Auth)    (ex: payments, public)
```

### Fluxo de uma requisição

1. **Timeout** — cancela requisições após 5s (configurável)
2. **API Key Auth** — valida `X-API-Key` (se enviado), identifica o tenant e coloca no context; rotas públicas usam tenant com `api_keys: []`
3. **Rate limit** — com API Key: limite por tenant (`rate_limit` do JSON); sem API Key: limite por IP (100/min padrão)
4. **Metrics** — contadores e histogramas Prometheus
5. **Logging** — método, path e duração
6. **Pipeline** — InitRequestContext (coloca tenant no RequestContext) → ResolveRoute (path → targets) → ProxyStage (forward com LoadBalancer e retry em 5xx)

---

## Estrutura do projeto

```
koda/
├── cmd/
│   ├── api/
│   │   └── main.go          # Entrada do gateway (carrega tenants do JSON, sobe :8080)
│   └── script/
│       ├── test-A/
│       │   └── main.go      # Backend de exemplo (payments, Basic Auth) na porta 9001
│       └── test-B/
│           └── main.go      # Backend de exemplo (payments, sem auth) na porta 9002
├── config/
│   └── tenants.json        # Configuração de tenants (TENANTS_FILE; ver seção abaixo)
├── internal/
│   ├── config/
│   │   └── tenants.go      # Loader de tenants a partir de JSON
│   ├── middleware/
│   │   ├── middleware.go   # Chain de middlewares
│   │   ├── auth.go         # Autenticação por X-API-Key e tenant (rotas públicas sem chave)
│   │   ├── logging.go      # Log de requisições
│   │   ├── metrics.go      # Prometheus (contador + duração)
│   │   ├── ratelimit.go    # Rate limit (por tenant com API Key; por IP sem auth)
│   │   └── timeout.go      # Timeout por requisição
│   ├── pipeline/
│   │   ├── context.go      # RequestContext (tenant, targets) no context
│   │   ├── init_context.go # Estágio: inicializa RequestContext
│   │   ├── resolve_route.go# Estágio: resolve path → targets
│   │   └── proxy_stage.go  # Estágio: forward para backend
│   ├── proxy/
│   │   ├── proxy.go        # Reverse proxy com retry em 5xx
│   │   └── loadbalancer.go # Round Robin + circuit breaker + health check
│   └── service/
│       └── registry.go     # Registry multi-tenant (API Keys → Tenant → Rotas)
├── go.mod
└── README.md
```

---

## Componentes principais

### 1. Config (`internal/config/tenants.go`)

- Carrega tenants de um arquivo JSON (`TENANTS_FILE` ou `config/tenants.json`).
- Aceita formato `{ "tenants": [ ... ] }` ou array direto `[ ... ]`.
- **LoadIntoRegistry(registry, path)** lê o arquivo e preenche o registry.

### 2. Registry (`internal/service/registry.go`)

- **Tenant**: nome, lista de API Keys, mapa `path → []targets`, rate limit.
- **Registry**: armazena tenants; `GetTenant(apiKey)` e `GetPublicTenant()` para auth; `GetRouteByPath(path)` para rotas públicas.
- Usado no middleware de auth e no pipeline (ResolveRoute) para resolver rotas por tenant.

### 3. Proxy (`internal/proxy/proxy.go`)

- **Reverse proxy** por target (cache de `httputil.ReverseProxy` por host).
- **responseRecorder**: intercepta resposta para ler status; só faz commit se não for 5xx (permite retry).
- **Forward(targets, loadBalancer, w, r)**: em loop, pega próximo target do LB, chama o proxy; se status ≥ 500, marca falha e tenta o próximo; se sucesso, faz commit e retorna.

### 4. Load Balancer (`internal/proxy/loadbalancer.go`)

- **Round Robin** entre targets saudáveis.
- **Circuit breaker**: após 3 falhas consecutivas o target é marcado unhealthy; após 10s tenta reativar.
- **Health check** em goroutine a cada 5s (GET no target); atualiza estado healthy/unhealthy.
- **MarkFail** / **MarkSuccess** usados pelo proxy para feedback.

### 5. Pipeline (`internal/pipeline/`)

| Estágio | Função |
|--------|--------|
| **InitRequestContext** | Coloca `RequestContext` no context; copia tenant (do auth) para uso nos estágios seguintes. |
| **ResolveRoute** | Resolve path → targets (tenant.Routes ou GetRouteByPath para rotas públicas); 404 se não achar. |
| **ProxyStage** | Faz forward para os targets via LoadBalancer; retry em 5xx; 503 se todos falharem. |

### 6. Middlewares (`internal/middleware/`)

| Middleware   | Função |
|-------------|--------|
| **Chain**   | Aplica uma sequência de middlewares (ordem: último na lista = mais externo). |
| **APIKeyAuth** | Lê `X-API-Key`; com chave valida e coloca tenant no context; sem chave usa tenant público (se existir). 401 só se enviar chave inválida. |
| **Logging** | Log de método, path e duração. |
| **Metrics** | `gateway_requests_total` e `gateway_request_duration_seconds` por path. |
| **Timeout** | `http.TimeoutHandler` (5s). |
| **RateLimiter** | Com API Key: limite por tenant (`rate_limit` do JSON). Sem API Key ou tenant com `api_keys: []`: limite por IP (100/min padrão). 429 quando excedido. |

---

## Como rodar

### Pré-requisitos

- Go 1.25+

### Gateway

```bash
go run cmd/api/main.go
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

### Exemplos de requisição

Com o `config/tenants.json` de exemplo e os backends test-A (:9001) e test-B (:9002) rodando:

```bash
# Pagamentos (ClienteA) — test-A exige Basic Auth; envie o header para o backend aceitar
curl -H "X-API-Key: 123456" -H "Authorization: Basic YWRtaW46cGFzc3dvcmQ=" http://localhost:8080/payments

# Orders (ClienteB) — target :9002 (test-B)
curl -H "X-API-Key: abcdef" http://localhost:8080/orders

# Rota pública (sem API Key)
curl http://localhost:8080/public
```

Variável de ambiente para usar outro arquivo de tenants: `TENANTS_FILE=/caminho/tenants.json`.

### Métricas Prometheus

```bash
curl http://localhost:8080/metrics
```

A rota `/metrics` não passa pela autenticação.

---

## Configuração de tenants (JSON)

Os tenants são carregados de um arquivo JSON. Por padrão o gateway usa `config/tenants.json`. Para outro caminho, defina a variável de ambiente `TENANTS_FILE`.

Exemplo `config/tenants.json`:

```json
{
  "tenants": [
    {
      "name": "ClienteA",
      "api_keys": ["123456"],
      "routes": { "/payments": ["http://localhost:9001"] },
      "rate_limit": 10
    },
    {
      "name": "Public",
      "api_keys": [],
      "routes": { "/public": ["http://localhost:9002"] },
      "rate_limit": 20
    }
  ]
}
```

Também é aceito um array direto no JSON: `[{ "name": "...", ... }, ...]`. Sem API Key (tenant com `api_keys: []`) o rate limit é por IP com limite padrão (100/min).

---

## Dependências

- **Prometheus client** (`github.com/prometheus/client_golang`): métricas e handler `/metrics`.

Demais dependências são indiretas (prometheus/common, procfs, etc.).

---

## Resumo técnico

| Recurso            | Implementação |
|--------------------|----------------|
| Multi-tenant       | Tenants carregados de JSON; Registry + API Key → Tenant → Rotas por path |
| Proxy              | `httputil.ReverseProxy` por target, retry em 5xx |
| Load balancing     | Round Robin + circuit breaker (3 falhas / 10s reset) |
| Health check       | GET periódico (5s) nos targets |
| Auth               | Header `X-API-Key` opcional; rotas públicas com tenant `api_keys: []`; `/metrics` sem auth |
| Rate limit         | Com API Key: por tenant (`rate_limit` no JSON). Sem: por IP (100/min). Estilo Kong. |
| Timeout            | 5s por requisição |
| Pipeline           | InitRequestContext → ResolveRoute → ProxyStage (modular) |
| Observabilidade    | Prometheus em `/metrics` + logs de requisição |