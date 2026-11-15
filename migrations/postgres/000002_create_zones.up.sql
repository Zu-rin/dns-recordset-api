CREATE TABLE zones (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id),
    name            VARCHAR(255) NOT NULL,
    status          VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
    soa_serial      BIGINT NOT NULL DEFAULT 0,
    soa_primary_ns  VARCHAR(255) NOT NULL DEFAULT 'ns1.dnsservice.example.',
    soa_admin_email VARCHAR(255) NOT NULL DEFAULT 'admin.dnsservice.example.',
    soa_refresh     INTEGER NOT NULL DEFAULT 3600,
    soa_retry       INTEGER NOT NULL DEFAULT 900,
    soa_expire      INTEGER NOT NULL DEFAULT 604800,
    soa_minimum_ttl INTEGER NOT NULL DEFAULT 300,
    version         BIGINT NOT NULL DEFAULT 1,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_zone_name UNIQUE (name)
);

CREATE INDEX idx_zones_tenant_id ON zones(tenant_id);
CREATE INDEX idx_zones_name ON zones(name);
CREATE INDEX idx_zones_status ON zones(status);
