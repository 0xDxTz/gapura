-- A server that waits for a world somebody uploaded: the id of that import. It
-- is suspended as long as this is set, and only that import may clean it up.
ALTER TABLE servers ADD COLUMN world_import TEXT NOT NULL DEFAULT '';
