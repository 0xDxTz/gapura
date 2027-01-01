-- The setting for the version of a game that came with its files, as long as
-- nobody knows which version that really is. '' = it is known. Installing it
-- again could fetch a newer one, which converts the world for good.
ALTER TABLE servers ADD COLUMN unknown_version TEXT NOT NULL DEFAULT '';
