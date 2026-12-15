# auth-server

![Go tests](https://github.com/krishna12572/auth-server/actions/workflows/test.yml/badge.svg)

A GraphQL authentication server in Go. Users log in with email and password and get a short-lived JWT access token plus a refresh token. Refresh tokens are stored in PostgreSQL, rotated on every use, and revoked on logout.

## Features

- **Login** with email and password (bcrypt hashing). Failed logins always say *"invalid email or password"* and take the same time, so the API never reveals which emails are registered
- **Access tokens**: JWT (HS256), valid for 1 hour
- **Refresh tokens**: random, valid for 24 hours, **rotated on every refresh** inside a database transaction, so a token can be used only once, even by concurrent requests
- **Only hashes are stored**: the database keeps the SHA-256 of each refresh token, so a leaked database contains no usable tokens
- **Logout** revokes the refresh token server-side
- **`me` query** returns the logged-in user from the `Authorization: Bearer` header
- **Fails safely**: the server refuses to start if `JWT_SECRET` is missing or shorter than 32 characters
- **Strict token checks**: only HS256 tokens with an expiry are accepted (`alg: none` and other algorithms are refused), and malformed tokens are rejected instead of crashing the server
- **CI**: `go vet`, unit tests and PostgreSQL integration tests (with the race detector) run on GitHub Actions on every push

## Tech stack

| Layer | Tool |
|---|---|
| Language | Go 1.26 |
| API | GraphQL with [gqlgen](https://gqlgen.com) |
| ORM | [Ent](https://entgo.io) (schema-as-code, generated client) |
| Database | PostgreSQL 16 (Docker) |
| Migrations | Ent auto-migration on startup, plus [Atlas](https://atlasgo.io) migration files |
| Auth | JWT ([golang-jwt/jwt v5](https://github.com/golang-jwt/jwt)) + bcrypt |

## How it works

```
login(email, password)
  └─ check bcrypt hash ─→ accessToken (JWT, 1h) + refreshToken (UUID, 24h, saved in DB)

any request  [Authorization: Bearer <accessToken>]
  └─ AuthMiddleware verifies the JWT once ─→ ViewerContext{UserID} in the request context
     (no header: anonymous; invalid or expired token: 401)

me
  └─ reads the viewer from the context ─→ { id, email }

refresh(refreshToken)
  └─ old token deleted ─→ new accessToken + new refreshToken

logout(refreshToken)
  └─ token deleted ─→ can no longer be used
```

---

## Getting started

### Requirements

- [Go 1.26+](https://go.dev/dl)
- [Docker Desktop](https://www.docker.com/products/docker-desktop)

### 1. Clone

```bash
git clone https://github.com/krishna12572/auth-server
cd auth-server
```

### 2. Create `.env`

```bash
cp .env.example .env          # Mac/Linux
copy .env.example .env        # Windows
```

Then set `JWT_SECRET` in `.env` to a random string of **at least 32 characters**.

Generate one on Mac/Linux:
```bash
openssl rand -base64 32
```

Generate one on Windows (PowerShell):
```powershell
$b = New-Object byte[] 32; [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($b); [Convert]::ToBase64String($b)
```

`.env` is git-ignored. Never commit it.

| Variable | Default | Purpose |
|---|---|---|
| `PORT` | `8082` | HTTP port |
| `DB_HOST` | `localhost` | PostgreSQL host (e.g. `db` if the server runs inside Docker Compose) |
| `DB_PORT` | `5432` | PostgreSQL port |
| `DB_USER` / `DB_PASSWORD` / `DB_NAME` | `auth` / `authpassword` / `authdb` | PostgreSQL credentials (local development only) |
| `DB_SSLMODE` | `disable` | PostgreSQL SSL mode (`require` in production) |
| `JWT_SECRET` | *(empty: you must set it)* | Key used to sign access tokens |

### 3. Start PostgreSQL

```bash
docker compose up -d --wait
```

`--wait` returns only when the database's healthcheck passes, so the next step never fails with "connection refused".

### 4. Run the server

```bash
go run .
```

The server starts at http://localhost:8082 and creates the database tables automatically. If a `DB_*` variable or `JWT_SECRET` is missing, it stops with a message naming it.

### 5. Create a test user

```bash
docker exec -it auth_postgres psql -U auth -d authdb
```

Then paste this and press Enter:

```sql
INSERT INTO users (email, password_hash, created_at)
VALUES ('admin@example.com', '$2a$10$92IXUNpkjO0rOQ5byMi.Ye4oKoEa3Ro9llC/.og/at2.uheWG/igi', NOW());
```

Type `\q` to exit. You can now log in as **admin@example.com** / **password**.

### Shortcut: the Makefile

On Linux, macOS, WSL or GitHub Codespaces, `make setup` creates `.env` with a random `JWT_SECRET`, and `make run` starts the database and the server.

```text
make help          list all tasks
make setup         create .env with a random JWT_SECRET
make db-up         start PostgreSQL and wait until it is healthy
make db-down       stop PostgreSQL
make run           start the database, then the server
make build         build bin/auth-server
make test-unit     unit tests (no database)
make test          all tests, including PostgreSQL integration tests
make lint          go vet + gofmt check
make fmt           format all Go code
make generate      regenerate Ent and gqlgen code
make migrate-diff  create a migration from schema changes (name=...)
make migrate       apply migrations with Atlas
```

---

## Using the API

Open **http://localhost:8082** for the GraphQL Playground. The API endpoint is `/query`.

### Log in
```graphql
mutation {
  login(email: "admin@example.com", password: "password") {
    accessToken
    refreshToken
  }
}
```

### Get the current user
In the Playground's **HTTP HEADERS** panel, add:
```json
{ "Authorization": "Bearer YOUR_ACCESS_TOKEN" }
```
```graphql
query {
  me {
    id
    email
  }
}
```

### Refresh tokens
```graphql
mutation {
  refresh(refreshToken: "YOUR_REFRESH_TOKEN") {
    accessToken
    refreshToken
  }
}
```
The old refresh token is deleted. Use the new one next time.

### Log out
```graphql
mutation {
  logout(refreshToken: "YOUR_REFRESH_TOKEN")
}
```

### Schema
```graphql
type Query {
  me: User
}

type Mutation {
  login(email: String!, password: String!): AuthPayload!
  refresh(refreshToken: String!): AuthPayload!
  logout(refreshToken: String!): Boolean!
}
```

---

## Tests

```bash
go test ./...
```

Unit tests (`graph/helpers_test.go`) check the real token code: signing and validation, wrong secrets, expired tokens, tokens without an expiry, tampered tokens, `alg: none` and other algorithms, malformed `user_id` claims, refresh-token hashing and bcrypt.

Integration tests (`graph/resolvers_integration_test.go`) run the real resolvers against PostgreSQL: login, `me`, refresh, logout, identical errors for unknown emails and wrong passwords, expired refresh tokens, and **8 concurrent refreshes with the same token, of which exactly one may succeed**. They run when `TEST_DATABASE_URL` is set and are skipped otherwise:

```bash
docker exec -it auth_postgres createdb -U auth authdb_test
TEST_DATABASE_URL="host=localhost port=5432 user=auth password=authpassword dbname=authdb_test sslmode=disable" go test -race ./...
```

Use a separate test database: the integration tests empty its tables. GitHub Actions runs both kinds of tests on every push, with a throwaway PostgreSQL.

## Project structure

```
auth-server/
├── .github/workflows/test.yml   # CI: go vet + unit and PostgreSQL integration tests
├── ent/
│   └── schema/
│       ├── user.go              # User: validated email type, password hash, refresh tokens
│       ├── refreshtoken.go      # RefreshToken: token, expiry, owner
│       └── privacy.go           # Privacy rules (defined, not yet enabled: see below)
├── graph/
│   ├── schema.graphqls          # GraphQL schema
│   ├── schema.resolvers.go      # login, refresh, logout, me
│   ├── resolver.go              # Root resolver (password checker is injectable for testing)
│   ├── middleware.go            # AuthMiddleware: validates the token once, sets ViewerContext
│   ├── tokens.go                # Issuing and rotating refresh tokens
│   ├── helpers.go               # JWT signing/validation, token hashing
│   ├── helpers_test.go          # Unit tests: tokens, hashing, bcrypt
│   ├── middleware_test.go       # Unit tests: AuthMiddleware
│   └── resolvers_integration_test.go  # PostgreSQL integration tests
├── migrations/                  # Atlas SQL migrations
├── docker-compose.yml           # PostgreSQL 16 with healthcheck and a data volume
├── atlas.hcl                    # Atlas config (reads DB_* with getenv)
├── Makefile                     # Project tasks (make help)
├── .env.example                 # Config template (safe to commit)
├── server.go                    # Entry point: loads .env, checks config, starts the server
└── server_test.go               # Unit tests: database URL building
```

## Possible improvements

- Rate-limit login attempts
- Add a `register` mutation instead of inserting users with SQL
- Enable Ent's privacy rules: they are defined in `ent/schema/privacy.go` but the generated code does not apply them yet (it needs Ent's privacy feature and a viewer in the request context)
- Detect refresh-token reuse (a used token presented again) and revoke all of that user's sessions

## License

MIT
