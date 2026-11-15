# DNSaaS Architecture

## Overview

Go-based DNS as a Service. Manages DNS zones and record sets via REST API, with zone transfer to BIND9 secondaries via hidden primary (XFRer).

## System Architecture

```
  API Consumers
       |
       | REST (HTTPS)
       v
  +----------+       DNS NOTIFY (UDP)      +-------------+
  | API      |-----------------------------| BIND9       |
  | (K8s)    |                             | Slaves (VM) |
  +----+-----+                             +------+------+
       |                                          |
       | R/W                               AXFR   |
       v                                   req    |
  +----------+                             +------v------+
  | Postgres |<------- Reads --------------|   XFRer     |
  +----------+                             | (Hidden Pri)|
                                           +-------------+
```

### Flow

1. API modifies DB, increments SOA serial (Unix epoch)
2. API sends DNS NOTIFY to BIND9 slaves
3. BIND9 sends AXFR request to XFRer
4. XFRer reads DB, responds with zone data
5. BIND9 serves updated records to clients

## Components

| Component | Binary | Deployment | Role |
|-----------|--------|------------|------|
| API | `cmd/api` | K8s | REST API for zone/record CRUD |
| XFRer | `cmd/xfrer` | K8s or VM | Hidden primary, serves AXFR |
| Migrate | `cmd/migrate` | Job/CLI | DB migrations |

## Architecture Pattern

Hexagonal Architecture (Clean Architecture):

```
Handler/XFRer (Adapter)  -->  UseCase  -->  Port (Interface)  -->  Domain (Entity)
```

- **Domain**: Entities (Tenant, Zone, RecordSet, Record), business rules
- **Port**: Repository/Service/Notifier interfaces
- **UseCase**: Business logic orchestration
- **Adapter**: PostgreSQL repos, HTTP handlers, DNS notifier, XFRer server

## Project Layout

```
cmd/{api,xfrer,migrate}/              # Entrypoints
api/
  openapi.yaml                        # OpenAPI 3.0 spec (single source of truth)
  oapi-codegen.yaml                   # Code generation config
internal/
  api/gen.go                          # Generated Echo server stubs + models
  domain/                             # Entities, errors
  port/{repository,service,notifier}/ # Interfaces
  usecase/                            # Business logic
  adapter/{postgres,mysql,dnsnotify}/ # DB & DNS implementations
  handler/                            # ServerInterface implementation
  handler/middleware/                  # Echo middleware (admin auth)
  xfrer/                              # DNS server (AXFR)
  config/                             # Configuration
migrations/postgres/                  # SQL migrations
playground/                           # Docker Compose E2E environment
  docker-compose.yaml
  bind9/named.conf
  e2e_test.py
deploy/bind9/                         # BIND9 config example
```

## Domain Model

```
Tenant (1) --< Zone (1) --< RecordSet (1) --< Record
```

- **Tenant**: `id(UUIDv7), name, is_admin` - Super admin can access all resources
- **Zone**: `id(UUIDv7), tenant_id, name(FQDN), status, soa_serial, soa_params, version`
- **RecordSet**: `id(UUIDv7), zone_id, name, type, ttl` - Unique per (zone_id, name, type)
- **Record**: `id(UUIDv7), record_set_id, value, priority`

### SOA Serial: Unix epoch time (current serial >= epoch ? serial+1 : epoch)

## Database

PostgreSQL primary, MySQL-ready via repository pattern.

```sql
tenants     -> id, name, description, is_admin
zones       -> id, tenant_id, name(UNIQUE), status, soa_*, version
record_sets -> id, zone_id, name, type, ttl, UNIQUE(zone_id, name, type)
records     -> id, record_set_id, value, priority, UNIQUE(record_set_id, value)
```

DB abstraction: Repository interfaces in `port/`, separate implementations per DB in `adapter/`. TransactionManager uses context propagation.

## API

Framework: **Echo v4** + **oapi-codegen** (OpenAPI 3.0 code generation)

- Server stubs, request/response models, routing are generated from `api/openapi.yaml`
- Regenerate: `make generate`

```
# Tenant-scoped (X-Tenant-ID header)
{GET,POST}     /v1/zones
{GET,PUT,DEL}  /v1/zones/{zoneID}
{GET,POST}     /v1/zones/{zoneID}/recordsets
{GET,PUT,DEL}  /v1/zones/{zoneID}/recordsets/{rsID}

# Super Admin (is_admin=true, per-operation middleware)
/v1/admin/tenants (CRUD)
/v1/admin/zones (list all)

# Health
GET /healthz, /readyz
```

### Multi-tenancy

Shared DB + row-level filtering via `tenant_id`. Auth placeholder: `X-Tenant-ID` header, replaceable with JWT middleware.

## XFRer

Library: **miekg/dns**

- Listens TCP :53 for AXFR only (REFUSED for other queries)
- `GetZoneWithRecords()` -> build SOA + RRs + SOA -> `Transfer.Out()`
- ACL for allowed BIND9 client IPs

## DNS NOTIFY

- Post-commit async goroutine in usecase layer
- UDP NOTIFY with SOA serial to all configured BIND9 slaves
- Failure logged, BIND9 SOA refresh as fallback

## Tech Stack

| | Library |
|---|---|
| HTTP | labstack/echo v4 |
| API codegen | oapi-codegen v2 (OpenAPI 3.0) |
| DB | jmoiron/sqlx + jackc/pgx v5 |
| DNS | miekg/dns |
| Migration | golang-migrate/migrate v4 |
| Config | caarlos0/env v11 |
| Logging | log/slog (stdlib) |
| UUID | google/uuid (v7) |

## Local Development

```bash
# Start playground (PostgreSQL, API, XFRer, BIND9)
make playground-up

# Run E2E test (create tenant/zone/records, verify DNS)
make playground-test

# Manual verification
dig @localhost -p 1053 www.example.com A

# Stop and cleanup
make playground-down
```
