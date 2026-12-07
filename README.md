# dns-recordset-api

[![CI](https://github.com/Zu-rin/dns-recordset-api/actions/workflows/ci.yml/badge.svg)](https://github.com/Zu-rin/dns-recordset-api/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

A multi-tenant DNS as a Service written in Go. Tenants manage zones and record sets through a REST API,
and the changes are served by standard DNS secondaries (BIND9) through zone transfer.

- **REST API** for zones and record sets, defined in OpenAPI
- **Hidden primary (XFRer)** that builds zones from PostgreSQL and serves them by NOTIFY / SOA / AXFR
- **Catalog zone (RFC 9432)**, so secondaries add and remove zones without per-zone configuration
- **Changes reach the secondaries within seconds** through DNS NOTIFY, with SOA refresh as fallback
- **Consistent serials**: record changes and SOA serial bumps share one transaction; serials are epoch based and never collide
- **Optimistic locking** on zones and record sets, and validation of every record value on write

## Architecture

```
  API clients
       |
       | REST
       v
  +----------+   DNS NOTIFY (zones, catalog)   +-------------+
  |   API    |-------------------------------->|    BIND9    |
  +----+-----+                                 | secondaries |
       |                                       +------+------+
       | read / write                     SOA / AXFR  |
       v                                              v
  +----------+                                 +-------------+
  | Postgres |<------------ read --------------|    XFRer    |
  +----------+                                 | hidden      |
                                               | primary     |
                                               +-------------+
```

| Component | Entrypoint | Role |
|---|---|---|
| API | `cmd/api` | REST API for tenants, zones and record sets |
| XFRer | `cmd/xfrer` | Hidden primary serving zones and the catalog zone |
| migrate | `cmd/migrate` | Database migrations |

See [docs/architecture.md](docs/architecture.md) for details and
[docs/design-decisions.md](docs/design-decisions.md) for the reasons behind the design.

## Quick start

Requirements: Docker with Compose, Python 3.9+ and `dig`.

```bash
make playground-up    # PostgreSQL, API, XFRer and BIND9
make playground-test  # E2E test: API operations through to dig results
```

Try it by hand. The playground registers the admin tenant `00000000-0000-7000-8000-000000000001`
from [playground/api-config.yaml](playground/api-config.yaml).

```bash
ADMIN=00000000-0000-7000-8000-000000000001

# Create a tenant (admin only)
TENANT=$(curl -s -X POST localhost:8080/v1/admin/tenants -H "X-Tenant-ID: $ADMIN" \
  -H 'Content-Type: application/json' -d '{"name": "demo"}' | jq -r .id)

# Create a zone and a record set
ZONE=$(curl -s -X POST localhost:8080/v1/zones -H "X-Tenant-ID: $TENANT" \
  -H 'Content-Type: application/json' -d '{"name": "example.com."}' | jq -r .id)
curl -s -X POST localhost:8080/v1/zones/$ZONE/recordsets -H "X-Tenant-ID: $TENANT" \
  -H 'Content-Type: application/json' \
  -d '{"name": "www", "type": "A", "ttl": 300, "records": [{"value": "192.0.2.1"}]}'

# Resolve through BIND9 (TCP, since Docker Desktop may not forward UDP)
dig @127.0.0.1 -p 1053 +tcp www.example.com A +short

make playground-down
```

## API

The API is defined in [api/openapi.yaml](api/openapi.yaml).

```
# Tenant-scoped (X-Tenant-ID header)
GET, POST         /v1/zones
GET, PUT, DELETE  /v1/zones/{zoneID}
GET, POST         /v1/zones/{zoneID}/recordsets
GET, PUT, DELETE  /v1/zones/{zoneID}/recordsets/{rsID}

# Admin tenants only
/v1/admin/tenants  (CRUD)
/v1/admin/zones    (list all)
```

Record values are RDATA in zone file syntax, for example `10 mail.example.com.` for MX.
Supported types: A, AAAA, CNAME, MX, TXT, NS, SRV, PTR, CAA.

> [!WARNING]
> The tenant is identified by the `X-Tenant-ID` header, which is trusted as is.
> This is a placeholder for real authentication. Do not expose the API to untrusted networks.

## Deployment

The build output is container images (`Dockerfile.api`, `Dockerfile.xfrer`, `Dockerfile.migrate`).
Deployment manifests are left to each environment.

- **Configuration**: YAML config files, overridden by environment variables.
  [deploy/config/](deploy/config/) lists every key with its default and environment variable.
- **BIND9**: configure the catalog zone once, as in [deploy/bind9/named.conf.example](deploy/bind9/named.conf.example).
- **Database**: PostgreSQL. Run `migrate` before starting the API and XFRer.

## Development

See [CONTRIBUTING.md](CONTRIBUTING.md).

```bash
make test       # unit tests
make lint       # golangci-lint
make generate   # regenerate code from api/openapi.yaml
```

## License

[MIT](LICENSE)
