# Mindscape API

Mindscape API is the backend service for **Mindscape**, a wellbeing reflection platform that turns daily self-check-ins and focus activity signals into clear, privacy-aware insights. It provides secure authentication, granular consent controls, focus/activity tracking, personalized baseline analytics, adaptive recommendations, safety safeguards, and an AI coach grounded in user-owned aggregate data.

> Mindscape is designed for reflection and self-awareness. It is **not a medical diagnosis tool and not an emergency service**.

## Highlights

- **Privacy-first by design** — per-signal consent, aggregate-only AI context, and permanent account/data deletion.
- **Personalized insights** — personal baseline (EWMA), stress/focus scoring, deviation detection, and explainable daily conditions.
- **Focus analytics** — Focus Room/session tracking, active-time rhythm, and Focus DNA (golden/stable/sluggish hours).
- **Actionable guidance** — 7-day burnout forecast, adaptive Recharge Quests, weekly reflection report, and AI Coach chat.
- **Safety-aware flows** — deterministic safety rules prioritized over AI responses; quests can pause during active safety state.
- **Production-minded backend** — structured error envelope, rate limiting, migration runner, graceful shutdown, and integration-tested core flows.

## Architecture Overview

```text
Client (Web/App)
   │  HTTPS (cookie-based auth)
   ▼
Fiber HTTP API (routes + middlewares)
   │  auth / consent / validation / rate limit / CORS
   ▼
Service Layer (business rules)
   │  check-in • activity • insight/baseline • focus DNA
   │  forecast • quests • weekly report • safety • coach
   ▼
Repository Layer (GORM/pgx queries)
   │
   ▼
PostgreSQL
   ├─ users, sessions, consents
   ├─ checkins, tags, activity/focus data
   ├─ daily summaries, forecasts, quests, safety events
   └─ coach messages/cache

AI Coach path (optional):
Coach Service → builds aggregate summary (no PII/raw content)
             → Gemini generateContent (server-side API key)
             → JSON validation / safety gate
             → deterministic fallback when unavailable
```

### Design principles

- **Consent before processing**: sensitive signals are gated by explicit user consent.
- **Aggregate-only AI input**: Coach receives numeric summaries only (no name, email, check-in notes, URLs, or keystrokes).
- **Deterministic safety**: crisis/safety handling is rule-based and never delegated to free-form model output.
- **Graceful degradation**: core coach responses still work via deterministic templates when LLM is not configured.

## Tech Stack

- **Language:** Go 1.26
- **Framework:** Fiber v2
- **Database:** PostgreSQL (GORM + pgx)
- **Auth:** JWT session token in `httpOnly` cookie
- **Migrations:** versioned SQL migrations (`migrations/*.sql`)
- **LLM (optional):** Google Gemini `generateContent` (server-side only)

## Project Structure

```text
configs/       environment config & validation
databases/     database connection & migration runner
migrations/    SQL migrations
models/        domain/data models
repositories/  data access layer
services/      business logic
handlers/      HTTP handlers
middlewares/   auth, consent, CORS, rate limiting, request guards
routes/        dependency wiring & route registration
dto/           request/response contracts
tests/         integration tests (requires TEST_DATABASE_URL)
utils/         response/error/validation helpers
docs/          implementation notes
schema.sql     full schema reference/manual setup
collection.json Postman collection
```

## Getting Started

### Prerequisites

- Go (version compatible with `go.mod`)
- PostgreSQL
- (Optional) Gemini API key for LLM-powered Coach responses

### 1. Clone and configure

```bash
git clone <your-repository-url>
cd BackendMindScape
cp .env.example .env
```

Update `.env` with at least:

- Database config: `DB_HOST`, `DB_PORT`, `DB_NAME`, `DB_USER`, `DB_PASSWORD` (or `DATABASE_URL`)
- `JWT_SECRET` (minimum 32 characters)
- `CORS_ORIGINS` (frontend origin)

Generate a secure JWT secret:

```bash
openssl rand -base64 48
```

### 2. Prepare database

Create an empty PostgreSQL database (for example: `mindscape`).

### 3. Run the API

```bash
go run .
```

On startup, the service will:

1. load and validate environment configuration,
2. connect to PostgreSQL,
3. apply pending SQL migrations,
4. start the demo-account cleanup scheduler,
5. serve the API on `PORT` (default `3000`).

## Configuration

See [`.env.example`](.env.example) for the full list. Key variables:

| Variable | Description |
|---|---|
| `APP_ENV` | `development` or `production` |
| `PORT` | HTTP port (`3000` or `:3000`) |
| `CORS_ORIGINS` | Comma-separated allowed frontend origins |
| `DATABASE_URL` / `DB_*` | PostgreSQL connection settings |
| `JWT_SECRET` | JWT signing secret (required, >= 32 chars) |
| `JWT_SESSION_TTL` | Session/JWT lifetime (default `720h`) |
| `COOKIE_SECURE` / `COOKIE_SAMESITE` | Auth cookie security settings |
| `GLOBAL_RATE_LIMIT_PER_MIN` | Global API rate limit (per IP) |
| `AUTH_RATE_LIMIT_PER_MIN` | Auth endpoint rate limit (per IP) |
| `COACH_RATE_LIMIT_PER_MIN` | Coach chat rate limit (per user) |
| `LLM_PROVIDER` | LLM provider (`gemini`) |
| `GEMINI_API_KEY` | Gemini API key (server-side only) |
| `LLM_MODEL` | Gemini model (default `gemini-3.8-flash`) |
| `LLM_TIMEOUT` | LLM request timeout (default `8s`) |

## AI Coach (Gemini) Setup

Coach works without an LLM by using deterministic fallback responses. To enable Gemini:

```env
LLM_PROVIDER=gemini
GEMINI_API_KEY=your_api_key
LLM_MODEL=gemini-3.8-flash
LLM_TIMEOUT=8s
```

Check startup logs:

- `Coach LLM aktif (provider=gemini, model=...)` — LLM is enabled.
- `Coach LLM tidak aktif ...` — LLM is not configured; fallback mode is used.

Optional live connectivity test (requires API key):

```bash
GEMINI_API_KEY=... LLM_MODEL=gemini-3.8-flash \
  go test ./services -run TestGeminiLiveAPI -v -count=1
```

## API Overview

Base path: `/api/v1`

### Public

- `GET /healthz`
- `POST /api/v1/auth/register`
- `POST /api/v1/auth/login`
- `POST /api/v1/auth/logout`
- `POST /api/v1/demo/start`

### Authenticated

- `GET /api/v1/me`
- `DELETE /api/v1/me/data`
- `GET/PUT /api/v1/consents`
- `POST/GET /api/v1/checkins`
- `GET /api/v1/activity-tags`
- `POST /api/v1/windows`
- `POST /api/v1/insights/recompute`
- `GET /api/v1/insights/today`
- `GET /api/v1/focus-dna`
- `GET/PUT /api/v1/focus-dna/schedule`
- `GET/PUT /api/v1/focus/tasks`
- `GET/PUT /api/v1/focus/notes`
- `GET /api/v1/forecast`
- `GET /api/v1/quests/today`
- `POST /api/v1/quests/:id/respond`
- `POST /api/v1/feedback`
- `GET /api/v1/reflection/weekly`
- `POST /api/v1/activity/sessions/start|heartbeat|stop`
- `GET /api/v1/activity/today`
- `GET /api/v1/activity/rhythm`
- `GET /api/v1/coach/insight`
- `POST /api/v1/coach/chat`
- `GET /api/v1/safety/status`
- `POST /api/v1/safety/help`
- `POST /api/v1/safety/events/:id/acknowledge`

For request/response details, see [`collection.json`](collection.json) and [`docs/IMPLEMENTATION.md`](docs/IMPLEMENTATION.md).

## Testing

Run unit tests:

```bash
go test ./...
```

Run integration tests (PostgreSQL required):

```bash
TEST_DATABASE_URL='postgres://user:pass@localhost:5432/mindscape_test?sslmode=disable' \
  go test ./tests -v
```

If `TEST_DATABASE_URL` is not set, integration tests are skipped automatically.

## Deployment

The service is a stateless Go HTTP API and can be deployed to a VM, container platform, or PaaS.

### Recommended production checklist

- Set `APP_ENV=production`.
- Use a strong `JWT_SECRET` (>= 32 chars).
- Use HTTPS and set `COOKIE_SECURE=true`.
- Set `CORS_ORIGINS` to explicit frontend origins (no wildcard).
- Use managed PostgreSQL or a secured PostgreSQL instance.
- Configure `DATABASE_URL` or `DB_*` credentials via secret manager/env vars.
- Run behind a reverse proxy (TLS termination, request logging, health checks).
- Monitor `GET /healthz` for readiness/liveness.

### Build and run (binary)

```bash
go build -o mindscape-api .
./mindscape-api
```

### Run with Docker (example)

Create a `Dockerfile` (example):

```dockerfile
FROM golang:1.26-alpine AS build
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /mindscape-api .

FROM alpine:3.20
WORKDIR /app
COPY --from=build /mindscape-api /usr/local/bin/mindscape-api
EXPOSE 3000
CMD ["mindscape-api"]
```

Build and run:

```bash
docker build -t mindscape-api .
docker run --env-file .env -p 3000:3000 mindscape-api
```

> Ensure the container can reach your PostgreSQL instance and that production cookie/CORS settings match your frontend deployment.

## Security & Privacy Notes

- Sensitive data access is controlled by per-signal consent.
- AI Coach receives aggregate numeric summaries only; personal identifiers, check-in notes, URLs, and keystroke content are not sent to the LLM.
- Safety handling is deterministic and prioritized over AI-generated responses.
- `DELETE /api/v1/me/data` permanently removes the account and derived data.

## Supporting Documents

- [`.env.example`](.env.example) — environment template
- [`docs/IMPLEMENTATION.md`](docs/IMPLEMENTATION.md) — implementation details/status
- [`collection.json`](collection.json) — Postman collection
- [`schema.sql`](schema.sql) — database schema reference
