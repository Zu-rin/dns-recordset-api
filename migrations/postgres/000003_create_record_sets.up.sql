CREATE TABLE record_sets (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    zone_id    UUID NOT NULL REFERENCES zones(id) ON DELETE CASCADE,
    name       VARCHAR(255) NOT NULL,
    type       VARCHAR(10) NOT NULL,
    ttl        INTEGER NOT NULL DEFAULT 300,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_recordset_name_type UNIQUE (zone_id, name, type)
);

CREATE INDEX idx_record_sets_zone_id ON record_sets(zone_id);
