# Atlas ERP Backend

Go backend for the Atlas ERP multi-tenant SaaS platform. The structure mirrors the existing church offering and pledges backend, but uses ERP tenant and module concepts instead of church-specific naming.

## Project Structure

```text
cmd/
  main.go              # Application entry point
  .env.example         # Environment template
libs/
  auth/                # JWT helpers
  configs/             # Environment config
  database/            # GORM connection, base model, migrations
  handlers/            # Shared HTTP error handlers
services/
  server.go            # HTTP server, CORS, health handler
  router.go            # Top-level routes
  core/                # Tenancy, auth, RBAC, module registry
    utils/              # Shared validators, cookies, email, errors, notifications
  modules/             # ERP business modules
```

## Multi-Tenancy

Tenant routes are scoped through `/tenant/{slug}/api`. The tenant middleware resolves the tenant, rejects suspended tenants, injects tenant context, and keeps module routers behind a module access check.

Core system routes live under `/api/system`. Public auth routes live under `/api/auth`, but public tenant signup is disabled; users activate accounts from invitations.

## Database Pooling

The API uses GORM with Go's built-in SQL connection pool. The pool is shared across tenants; tenant isolation is handled through tenant-scoped queries, not separate database connections per tenant.

Recommended starting values:

```text
DB_MAX_IDLE_CONNS=10
DB_MAX_OPEN_CONNS=50
DB_CONN_MAX_LIFETIME_MINUTES=60
DB_CONN_MAX_IDLE_TIME_MINUTES=15
DB_SLOW_QUERY_THRESHOLD_MS=200
```

For high traffic production deployments, place PgBouncer between the API and PostgreSQL later.

## Client Onboarding

Atlas ERP uses an admin-assisted onboarding flow:

1. A system admin creates the tenant with `POST /api/system/tenants`.
2. The system admin enables modules with `POST /api/system/tenants/{id}/modules`.
3. The system admin invites the first tenant admin with `POST /api/system/tenants/{id}/invite-admin`.
4. The tenant admin activates the account with `POST /api/auth/accept-invite`.
5. The tenant admin can invite staff with `POST /tenant/{slug}/api/users/invite`.

Auth also supports refresh tokens, forgot/reset password, optional HTTP-only cookies, login rate limiting, and tenant-token matching for tenant-scoped APIs.

Session management endpoints:

- `GET /api/auth/sessions`
- `DELETE /api/auth/sessions/{id}`
- `POST /api/auth/logout-all`

## Modules

The first scaffold includes module folders for:

- Sales and CRM
- Inventory
- Finance
- Human Resources
- Projects
- Suppliers

Sales includes the first tenant-scoped customer CRUD endpoints at `/tenant/{slug}/api/sales/customers`.

## Getting Started

1. Copy `cmd/.env.example` to `cmd/.env`.
2. Set `DATABASE_URL`, `JWT_SECRET`, and the `SYSTEM_ADMIN_*` bootstrap values.
3. Run migrations:

```sh
go run ./cmd -migrate
```

4. Start the API:

```sh
go run ./cmd
```
