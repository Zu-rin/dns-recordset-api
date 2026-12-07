-- Deleted tenants become active again, since their rows cannot be removed while zones reference them.
-- Fails if a deleted tenant shares its name with another tenant.
DROP INDEX uq_tenants_name_live;
ALTER TABLE tenants ADD CONSTRAINT tenants_name_key UNIQUE (name);
CREATE INDEX idx_tenants_name ON tenants(name);
ALTER TABLE tenants DROP COLUMN deleted_at;
