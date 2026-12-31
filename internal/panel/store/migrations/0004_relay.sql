-- Players come through a machine with a public address. What the panel itself
-- publishes is in settings: "relay" and "relay_ports".
ALTER TABLE nodes ADD COLUMN relay_code TEXT NOT NULL DEFAULT '';     -- sealed; '' = the panel's relay, if that is on
ALTER TABLE nodes ADD COLUMN relay_address TEXT NOT NULL DEFAULT '';  -- of the relay in it, to show
ALTER TABLE servers ADD COLUMN relay INTEGER NOT NULL DEFAULT 0;
