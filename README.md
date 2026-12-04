# HelpDesk AI

The backend for a customer support team. Customers raise tickets, staff reply, and a **background AI triage agent** reads every new ticket, searches similar resolved tickets and the knowledge base, and proposes a category, a priority, a reply draft and a summary. Staff approve or reject the draft. **A person always decides what is sent.**

Go · Gin · GORM · PostgreSQL 16 · golang-migrate · zap · any OpenAI-compatible LLM (Ollama by default)

## Quick start (Docker Compose)

```bash
cp .env.example .env                                   # then set POSTGRES_PASSWORD and JWT_SECRET
docker compose up --build -d                            # db + ollama + api; migrations run at startup
docker compose exec ollama ollama pull llama3.2         # once; the model is kept in a volume
docker compose exec api /app/seed                       # demo data (password = SEED_PASSWORD)
curl localhost:8080/readyz                              # {"status":"ready"}
docker compose logs -f api                              # watch the triage worker
```

Seeded accounts: `admin@helpdesk.local`, `priya@helpdesk.local` and `arjun@helpdesk.local` (staff), `asha@example.com` and `ravi@example.com` (customers).

To use a hosted model instead of Ollama, set `LLM_BASE_URL`, `LLM_API_KEY` and `LLM_MODEL` in `.env`, and `COMPOSE_LLM_BASE_URL` to the same URL.

## Run on the host (for development)

```bash
docker compose up -d db
go run ./cmd/seed
go run ./cmd/api                 # Ollama must be running on localhost:11434
go run ./cmd/triage -id=11       # dry-run the agent on one ticket; saves nothing
```

## Tests

Tests use a real Postgres. Each package gets its own temporary database, created and dropped automatically.

```bash
docker compose up -d db
# TEST_DATABASE_URL is read from .env, e.g. postgres://helpdesk:<pw>@localhost:5434/helpdesk?sslmode=disable
go test -race -cover ./...
```

Without `TEST_DATABASE_URL`, the database tests are skipped. The AI tests never need a model: they use a scripted fake LLM.

## Architecture

```
cmd/api        config → DB (+migrations) → LLM client → worker pool → router → graceful shutdown
cmd/seed       demo data;  cmd/triage  one-ticket dry run
internal/
  config       .env → Config
  model        User, Ticket, Message, KBArticle, AIDraft (+ enums)
  repository   GORM + SQL; full-text search; Store groups repos and runs transactions
  service      the rules: who may do what, status changes, approval
  handler      Gin handlers, request DTOs, response shapes (customer vs staff), router
  middleware   auth, roles, request ID, access log, recovery, CORS, rate limit, security headers
  ai           OpenAI-format HTTP client + generic agent loop
  triage       triage tools and prompt, worker (saves drafts), worker pool
migrations/    versioned SQL, embedded in the binary
```

A request goes `handler → service → repository`. Handlers never touch SQL, and services never touch HTTP.

### How a new ticket flows

1. `POST /tickets`: the handler validates the body and takes the customer ID from the token.
2. The service saves the ticket with `triage_status = pending` and calls `pool.Enqueue(id)`, which never blocks.
3. The handler returns **201** at once.
4. A worker picks the ID from the buffered channel and runs the agent with a time limit (`TRIAGE_TIMEOUT`, 90 s by default).
5. The agent searches similar resolved tickets and the KB, calls `set_triage` and `draft_reply` (these only fill an in-memory result), then answers with a summary.
6. If both write tools ran, one transaction saves an `AIDraft` (`pending_review`) and marks triage `done`. Otherwise triage is marked `failed`.
7. Staff `GET /tickets/:id/ai-draft`, then approve (optionally edited), reject, or re-run.

## Endpoints

| Method | Path | Who | Notes |
|---|---|---|---|
| POST | `/api/v1/auth/register` | public | Always creates a customer → 201 |
| POST | `/api/v1/auth/login` | public | Access (15 min) + refresh (7 days) tokens |
| POST | `/api/v1/auth/refresh` | public | Rotates: the old refresh token stops working |
| POST | `/api/v1/auth/logout` | public | Deletes the refresh token → 204 |
| GET | `/api/v1/auth/me` | logged in | Current user |
| POST | `/api/v1/tickets` | customer | → 201, triage queued |
| GET | `/api/v1/tickets` | logged in | Customers: own. Staff: `status, priority, category, assignee=me, page, limit` |
| GET | `/api/v1/tickets/:id` | owner or staff | Another customer's ticket → 404. Customers never see internal notes |
| POST | `/api/v1/tickets/:id/messages` | owner or staff | Staff may send `"internal": true` |
| PATCH | `/api/v1/tickets/:id` | staff | status, priority, category, assignee_id (0 = unassign). Customers may only `{"status":"closed"}` their own |
| GET | `/api/v1/tickets/:id/ai-draft` | staff | Latest draft |
| POST | `/api/v1/tickets/:id/ai-draft/approve` | staff | Optional `{"reply": "..."}`; one transaction |
| POST | `/api/v1/tickets/:id/ai-draft/reject` | staff | Optional `{"reason": "..."}` |
| POST | `/api/v1/tickets/:id/triage` | staff | Re-run → 202; 409 while pending |
| GET | `/api/v1/kb`, `/api/v1/kb/:id` | staff | `?search=` uses full-text search |
| POST / PUT / DELETE | `/api/v1/kb[/:id]` | admin | |
| GET | `/api/v1/admin/users` | admin | |
| PATCH | `/api/v1/admin/users/:id/role` | admin | Not your own role |
| GET | `/api/v1/admin/stats` | admin | Counts by status, avg first response, draft approval rate |
| GET | `/healthz`, `/readyz` | public | Alive / database reachable |

Every error has the same shape: `{"code": "...", "message": "...", "details": {"field": "problem"}}`.

The Postman collection is `helpdesk-ai.postman_collection.json`. Run its folders in order.

## Configuration

| Variable | Default | Meaning |
|---|---|---|
| `DATABASE_URL` | required | Postgres URL |
| `JWT_SECRET` | required | ≥ 32 characters |
| `APP_ENV` | `production` | `development` = readable logs |
| `PORT` | `8080` | |
| `LLM_BASE_URL` | `http://localhost:11434/v1` | Any OpenAI-compatible API |
| `LLM_API_KEY` | empty | Sent as `Bearer` when set |
| `LLM_MODEL` | `llama3.2` | |
| `TRIAGE_WORKERS` | `1` | Keep 1–2 with a local model |
| `TRIAGE_TIMEOUT` | `90s` | Per ticket. A 3B model on a laptop CPU needs ~3–4 min |
| `CORS_ORIGINS` | `http://localhost:3000` | Comma-separated |
| `RATE_LIMIT_PER_MIN` | `100` | Per client IP, all API routes |
| `AUTH_RATE_LIMIT_PER_MIN` | `5` | Per client IP, login and register |
| `SEED_PASSWORD` | — | Password for every seeded account |
| `TEST_DATABASE_URL` | — | Enables database tests |

## Common problems

- `llm status 404: model "llama3.2" not found`: pull the model (`docker compose exec ollama ollama pull llama3.2`).
- `connection refused` from inside Docker: use `http://ollama:11434/v1`, not `localhost`.
- Triage marked failed with `context deadline exceeded`: the model is slower than `TRIAGE_TIMEOUT`. Raise it, or use a faster or hosted model.
- Triage failed with `too many steps`: the model kept calling tools. `MaxSteps` (8) is the safety net. A staff member can re-run triage.
