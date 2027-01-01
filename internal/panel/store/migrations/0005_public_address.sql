-- Where players elsewhere connect when that is neither the node nor a relay,
-- for example the address of a tunnel: "host" or "host:port"; '' = none.
ALTER TABLE servers ADD COLUMN public_address TEXT NOT NULL DEFAULT '';
