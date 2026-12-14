# auth-server

![Go tests](https://github.com/krishna12572/auth-server/actions/workflows/test.yml/badge.svg)

A GraphQL authentication server in Go. Users log in with email and password and get a short-lived JWT access token plus a refresh token. Refresh tokens are stored in PostgreSQL, rotated on every use, and revoked on logout.

## Features

- **Login** with email and password (bcrypt hashing)
- **Access tokens**: JWT (HS256), valid for 1 hour
- **Refresh tokens**: random UUIDs stored in the database, valid for 24 hours, **rotated on every refresh** (the old one stops working)
- **Logout** revokes the refresh token server-side
- **`me` query** returns the logged-in user from the `Authorization: Bearer` header
- **Fails safely**: the server refuses to start if `JWT_SECRET` is missing or shorter than 32 characters
- **CI**: `go vet` and `go test` run on GitHub Actions on every push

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

me  [Authorization: Bearer <accessToken>]
  └─ verify JWT signature and expiry ─→ { id, email }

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
| `DB_USER` / `DB_PASSWORD` / `DB_NAME` | `auth` / `authpassword` / `authdb` | PostgreSQL credentials (local development only) |
| `DB_PORT` | `5432` | PostgreSQL port |
| `JWT_SECRET` | *(empty: you must set it)* | Key used to sign access tokens |

### 3. Start PostgreSQL

```bash
docker compose up -d
```

### 4. Run the server

```bash
go run .
```

The server starts at http://localhost:8082 and creates the database tables automatically.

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
go test -v ./...
```

The tests cover password hashing and salting, JWT creation, expired tokens, wrong-secret detection, tampered tokens, the login flow and refresh-token uniqueness. They don't need a database. The same checks run automatically on GitHub Actions for every push.

## Project structure

```
auth-server/
├── .github/workflows/test.yml   # CI: go vet + go test on every push
├── ent/
│   └── schema/
│       ├── user.go              # User: validated email type, password hash, refresh tokens
│       ├── refreshtoken.go      # RefreshToken: token, expiry, owner
│       └── privacy.go           # Privacy rules (admin / owner / no viewer)
├── graph/
│   ├── schema.graphqls          # GraphQL schema
│   ├── schema.resolvers.go      # login, refresh, logout, me
│   ├── resolver.go              # Root resolver (password checker is injectable for testing)
│   └── helpers.go               # JWT signing and validation
├── migrations/                  # Atlas SQL migrations
├── auth_test.go                 # Unit tests
├── docker-compose.yml           # PostgreSQL 16
├── atlas.hcl                    # Atlas config (reads DB settings from .env)
├── .env.example                 # Config template (safe to commit)
└── server.go                    # Entry point: loads .env, checks config, starts the server
```

## Possible improvements

- Return the same error for "user not found" and "wrong password", so attackers can't tell which emails are registered
- Rate-limit login attempts
- Add a `register` mutation instead of inserting users with SQL
- Add integration tests against a real PostgreSQL instance (e.g. with testcontainers)

## License

MIT
