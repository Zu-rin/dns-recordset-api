-- Record values stay in RDATA format; only the schema is restored.
ALTER TABLE records ADD COLUMN priority SMALLINT;

DROP INDEX uq_zones_name_live;
ALTER TABLE zones ADD CONSTRAINT uq_zone_name UNIQUE (name);

ALTER TABLE record_sets DROP COLUMN version;

ALTER TABLE tenants ALTER COLUMN id SET DEFAULT gen_random_uuid();
ALTER TABLE zones ALTER COLUMN id SET DEFAULT gen_random_uuid();
ALTER TABLE record_sets ALTER COLUMN id SET DEFAULT gen_random_uuid();
ALTER TABLE records ALTER COLUMN id SET DEFAULT gen_random_uuid();
