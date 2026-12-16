-- Zidd: [FILE: migrations/00001_init_pokemon.up.sql] Migrasi UP versi 1 — membuat tabel pokemon + seed starter.
CREATE TABLE IF NOT EXISTS pokemon (
    id      INTEGER PRIMARY KEY CHECK (id > 0),
    name    TEXT    NOT NULL UNIQUE,
    base_xp INTEGER NOT NULL CHECK (base_xp >= 0),
    types   TEXT[]  NOT NULL DEFAULT '{}'
);

-- Zidd: Seed 3 starter pokemon; ON CONFLICT DO NOTHING membuatnya aman dijalankan ulang.
INSERT INTO pokemon (id, name, base_xp, types) VALUES
    (1, 'bulbasaur',  64, ARRAY['grass', 'poison']),
    (4, 'charmander', 62, ARRAY['fire']),
    (7, 'squirtle',   63, ARRAY['water'])
ON CONFLICT DO NOTHING;
