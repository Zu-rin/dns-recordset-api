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
  | (K8s)    |                             | secondaries |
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

Record changes:

1. API modifies DB and increments the SOA serial in the same transaction
2. API sends DNS NOTIFY to BIND9 secondaries
3. BIND9 queries the SOA serial from XFRer, then requests AXFR if it is newer
4. XFRer reads DB, responds with zone data
5. BIND9 serves updated records to clients

Zone creation and deletion:

1. API creates or deletes the zone and increments the catalog zone serial in the same transaction
2. API sends DNS NOTIFY for the catalog zone
3. BIND9 transfers the catalog zone, then adds zones that joined it (and transfers them) and removes zones that left it

## Components

| Component | Binary | Deployment | Role |
|-----------|--------|------------|------|
| API | `cmd/api` | K8s | REST API for zone/record CRUD |
| XFRer | `cmd/xfrer` | K8s or VM | Hidden primary, serves SOA and AXFR |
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
- **dnsrr**: Record value parsing shared by API validation and XFRer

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
  dnsrr/                              # RDATA parsing and validation
  adapter/{postgres,dnsnotify}/       # DB & DNS implementations
  handler/                            # ServerInterface implementation
  handler/middleware/                  # Echo middleware (admin auth)
  xfrer/                              # DNS server (AXFR)
  config/                             # Configuration
migrations/postgres/                  # SQL migrations
playground/                           # Docker Compose E2E environment
  docker-compose.yaml
  bind9/named.conf
  api-config.yaml, xfrer-config.yaml  # Config files
  e2e_test.py
deploy/bind9/                         # BIND9 config example
deploy/config/                        # Config file examples (all keys, defaults, env names)
```

## Domain Model

```
Tenant (1) --< Zone (1) --< RecordSet (1) --< Record
```

- **Tenant**: `id(UUIDv7), name, is_admin` - Super admin can access all resources
- **Zone**: `id(UUIDv7), tenant_id, name(FQDN), status, soa_serial, soa_params, version`
- **RecordSet**: `id(UUIDv7), zone_id, name, type, ttl, version` - Unique per (zone_id, name, type)
- **Record**: `id(UUIDv7), record_set_id, value` - `value` is RDATA in presentation format

### SOA Serial

- Unix epoch time (current serial >= epoch ? serial+1 : epoch), computed in a single UPDATE so concurrent changes never share a serial
- A re-created zone continues from the serial of the deleted zone with the same name

### Record Values

Values are RDATA in zone file presentation format, parsed with miekg/dns.
Relative names are resolved against the zone and stored as absolute names.

| Type | Example value |
|---|---|
| A / AAAA | `192.0.2.1` / `2001:db8::1` |
| CNAME / NS / PTR | `www.example.com.` (or relative `www`) |
| MX | `10 mail.example.com.` |
| SRV | `10 60 5060 sip.example.com.` (priority weight port target) |
| TXT | `"v=spf1 -all"` (quoted) |
| CAA | `0 issue "letsencrypt.org"` |

Rejected: unparsable values, duplicates, more than one CNAME, CNAME at the apex.

## Database

PostgreSQL. Other DBs can be added as new adapters behind the repository interfaces.

```sql
tenants     -> id, name(UNIQUE while not deleted), description, is_admin, deleted_at
zones       -> id, tenant_id, name(UNIQUE while not DELETED), status, soa_*, version
catalog     -> soa_serial (single row)
record_sets -> id, zone_id, name, type, ttl, version, UNIQUE(zone_id, name, type)
records     -> id, record_set_id, value, UNIQUE(record_set_id, value)
```

Unique violations are returned as 409.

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

### Optimistic Locking

`PUT /v1/zones/{zoneID}` and `PUT /v1/zones/{zoneID}/recordsets/{rsID}` require the `version` from the last read.
A mismatch returns 409. Record set changes do not change the zone version.

### Multi-tenancy

Shared DB + row-level filtering via `tenant_id`. Auth placeholder: `X-Tenant-ID` header, replaceable with JWT middleware.

A tenant can be deleted only when it has no zones left (409 otherwise). It is soft deleted, since its deleted zones still reference it, and its name can be reused. A deleted tenant cannot create zones (403), and a deleted admin loses admin access until the API restarts and restores it from the config file.

Admin routes require an existing admin tenant. On startup the API reads `admin_tenants` from its config file and creates them, or overwrites name, description and `is_admin` of the tenant with the same ID. Admin tenants not in the file are left unchanged.

```yaml
admin_tenants:
  - id: 00000000-0000-7000-8000-000000000001
    name: admin
    description: Super Admin
```

## XFRer

Library: **miekg/dns**

- Listens on UDP and TCP :53
  - SOA query (UDP/TCP): lets secondaries compare serials before transferring
  - AXFR (TCP only): SOA + RRs + SOA, split into messages of up to 16 KiB
  - Anything else: REFUSED. Unknown zone: NOTAUTH
- ACL for allowed BIND9 client IPs, applied to all queries
- Serves active zones only. Deleted, pending and unknown zones: NOTAUTH
- Reads zone and records in one read-only snapshot, so serial and data always match
- Adds the SOA primary NS as apex NS when the zone has none, since secondaries reject a zone without NS
- Also serves the catalog zone (see below)

## Catalog Zone

XFRer serves a catalog zone (RFC 9432, version 2) that lists all active zones. BIND9 is configured with this one zone only, and adds or removes member zones as the catalog changes.

```
catalog.dnsaas.internal.                       0 IN SOA invalid. invalid. <serial> 300 60 2419200 0
catalog.dnsaas.internal.                       0 IN NS  invalid.
version.catalog.dnsaas.internal.               0 IN TXT "2"
<zone id>.zones.catalog.dnsaas.internal.       0 IN PTR example.com.
```

- Name: `dns.catalog_zone` (API) and `catalog_zone` (XFRer), default `catalog.dnsaas.internal.`. Both must match the BIND9 config
- Tenants cannot create zones at or below the catalog zone name (400)
- Member label is the zone ID. A re-created zone gets a new ID, so BIND9 treats it as a new zone and does not keep data of the deleted one
- The serial is stored in the `catalog` table and bumped with `GREATEST(serial + 1, epoch)` in the transaction that creates or deletes a zone. All zone creations and deletions therefore wait on this one row; record changes do not touch it
- SOA expire is 4 weeks, since a secondary stops updating every member zone once the catalog expires
- BIND9 config: `deploy/bind9/named.conf.example`. BIND9 applies catalog changes at most every `min-update-interval` (default 5s)

## DNS NOTIFY

- Post-commit async goroutine in usecase layer, 5s timeout
- UDP NOTIFY with SOA serial to all servers in `dns.secondary_servers` (disabled when empty)
- Record set and SOA changes notify the zone; zone creation and deletion notify the catalog zone
- Failure (including non-NOERROR rcode) logged, BIND9 SOA refresh as fallback
- NOTIFY comes from the API, not from the zone's primary (XFRer), so BIND9 needs `allow-notify` for the API addresses (see `deploy/bind9/named.conf.example`)

## Configuration

API and XFRer read a YAML config file, then apply environment variables on top.
Precedence: built-in defaults < config file < environment variables.

| | Config file | Path variable |
|---|---|---|
| API | `/etc/dnsaas/api-config.yaml` | `API_CONFIG_FILE` |
| XFRer | `/etc/dnsaas/xfrer-config.yaml` | `XFRER_CONFIG_FILE` |

- `deploy/config/*.example.yaml` lists every key with its default and the environment variable that overrides it
- If the file does not exist, the process logs a warning and starts with defaults and environment variables when the default path is used, and fails to start when the path variable is set
- Unknown keys and invalid values stop the process on startup
- An environment variable set to an empty string does not override the file
- Secrets such as `DB_PASSWORD` should be passed by environment variables (e.g. from a Kubernetes Secret), not written in the file
- migrate is a one-shot job and reads environment variables only (`DB_*`)

## Tech Stack

| | Library |
|---|---|
| HTTP | labstack/echo v4 |
| API codegen | oapi-codegen v2 (OpenAPI 3.0) |
| DB | jmoiron/sqlx + jackc/pgx v5 |
| DNS | miekg/dns |
| Migration | golang-migrate/migrate v4 |
| Config | gopkg.in/yaml.v3 (config file), caarlos0/env v11 (env overrides) |
| Logging | log/slog (stdlib) |
| UUID | google/uuid (v7) |

## Local Development

```bash
# Start playground (PostgreSQL, API, XFRer, BIND9)
make playground-up

# Run unit tests
make test

# Run golangci-lint (version pinned in Makefile, no install needed)
make lint

# Run E2E test (create/update/delete via API, verify each change with dig)
make playground-test

# Manual verification (TCP, since Docker Desktop may not forward UDP)
dig @127.0.0.1 -p 1053 +tcp www.example.com A

# Stop and cleanup
make playground-down
```
