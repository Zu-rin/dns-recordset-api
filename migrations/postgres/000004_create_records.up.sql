CREATE TABLE records (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    record_set_id UUID NOT NULL REFERENCES record_sets(id) ON DELETE CASCADE,
    value         TEXT NOT NULL,
    priority      SMALLINT,
    CONSTRAINT uq_record_value UNIQUE (record_set_id, value)
);

CREATE INDEX idx_records_record_set_id ON records(record_set_id);
