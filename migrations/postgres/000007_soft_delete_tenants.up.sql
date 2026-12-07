-- Tenants are soft deleted, since their deleted zones keep referencing them.
ALTER TABLE tenants ADD COLUMN deleted_at TIMESTAMPTZ;

-- Names can be reused after a tenant is deleted
ALTER TABLE tenants DROP CONSTRAINT tenants_name_key;
DROP INDEX IF EXISTS idx_tenants_name;
CREATE UNIQUE INDEX uq_tenants_name_live ON tenants(name) WHERE deleted_at IS NULL;
