CREATE ROLE dbg_super LOGIN SUPERUSER PASSWORD 'super-secret';
CREATE ROLE dbg_ro LOGIN PASSWORD 'ro-secret';
CREATE ROLE dbg_rw LOGIN PASSWORD 'rw-secret';
CREATE ROLE dbg_owner LOGIN PASSWORD 'owner-secret';

CREATE TABLE orders (
	id bigint PRIMARY KEY,
	customer_id bigint NOT NULL,
	total numeric(10, 2) NOT NULL,
	created_at timestamptz NOT NULL
);
INSERT INTO orders
SELECT g, g % 1000, (g % 500)::numeric, now() - g * interval '1 minute'
FROM generate_series(1, 200000) g;
ANALYZE orders;

GRANT SELECT ON orders TO dbg_ro, dbg_rw, dbg_owner;
GRANT INSERT, UPDATE, DELETE ON orders TO dbg_rw, dbg_owner;
GRANT CREATE ON SCHEMA public TO dbg_owner;

CREATE TABLE notes (id int PRIMARY KEY, body text);
INSERT INTO notes VALUES (1, NULL), (2, ''), (3, 'has, comma'), (4, 'say "hi"');
GRANT SELECT ON notes TO dbg_ro, dbg_rw, dbg_owner;
