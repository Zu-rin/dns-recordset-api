-- Single row holding the SOA serial of the catalog zone.
CREATE TABLE catalog (
    id         BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (id),
    soa_serial BIGINT NOT NULL
);

INSERT INTO catalog (soa_serial) VALUES (EXTRACT(EPOCH FROM NOW())::BIGINT);

-- Catalog members are read by status on every catalog transfer
CREATE INDEX idx_zones_active_name ON zones(name) WHERE status = 'ACTIVE';
