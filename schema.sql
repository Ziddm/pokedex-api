-- Zidd: Schema tabel pokemon di PostgreSQL.
-- Constraint PRIMARY KEY pada id dan UNIQUE pada name menjamin integritas data langsung di level database
-- (sehingga 2 request paralel mustahil menyisipkan ID atau nama duplikat, sama seperti Lock di memoryStore).
CREATE TABLE IF NOT EXISTS pokemon (
    id      INTEGER PRIMARY KEY CHECK (id > 0),
    name    TEXT    NOT NULL UNIQUE,
    base_xp INTEGER NOT NULL CHECK (base_xp >= 0),
    types   TEXT[]  NOT NULL DEFAULT '{}'
);

-- Zidd: Seed 3 starter pokemon agar konsisten dengan newPokemonStore().
-- ON CONFLICT DO NOTHING membuat script ini aman dijalankan ulang tanpa error duplikat.
INSERT INTO pokemon (id, name, base_xp, types) VALUES
    (1, 'bulbasaur',  64, ARRAY['grass', 'poison']),
    (4, 'charmander', 62, ARRAY['fire']),
    (7, 'squirtle',   63, ARRAY['water'])
ON CONFLICT DO NOTHING;
