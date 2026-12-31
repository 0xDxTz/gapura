-- The node may ask the home router to pass ports on.
ALTER TABLE nodes ADD COLUMN open_ports INTEGER NOT NULL DEFAULT 0;
