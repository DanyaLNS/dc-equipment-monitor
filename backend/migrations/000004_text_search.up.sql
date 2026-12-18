-- 000004: índices para búsqueda de texto (trigram)
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE INDEX IF NOT EXISTS equipment_name_trgm ON equipment USING GIN (lower(name) gin_trgm_ops);
CREATE INDEX IF NOT EXISTS equipment_inv_trgm ON equipment USING GIN (lower(inventory_number) gin_trgm_ops);
CREATE INDEX IF NOT EXISTS equipment_addr_trgm ON equipment USING GIN (lower(address) gin_trgm_ops);