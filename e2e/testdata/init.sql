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

-- Tables for the write scenarios; reads never touch them.
CREATE TABLE accounts (id int PRIMARY KEY, owner text NOT NULL, balance numeric NOT NULL);
INSERT INTO accounts SELECT g, 'owner' || g, 100 FROM generate_series(1, 50) g;
CREATE TABLE entries (
	id int PRIMARY KEY,
	account_id int NOT NULL REFERENCES accounts ON DELETE CASCADE,
	amount numeric NOT NULL
);
INSERT INTO entries SELECT g, g % 50 + 1, 1 FROM generate_series(1, 500) g;
ANALYZE accounts;
ANALYZE entries;
GRANT SELECT, INSERT, UPDATE, DELETE ON accounts, entries TO dbg_rw, dbg_owner;

-- Tables for the ddl scenarios, owned by the role that may drop them.
CREATE TABLE small_scratch AS SELECT g AS id FROM generate_series(1, 10) g;
CREATE TABLE big_scratch AS SELECT g AS id FROM generate_series(1, 1000) g;
ANALYZE small_scratch;
ANALYZE big_scratch;
CREATE TABLE unanalyzed_scratch (id int) WITH (autovacuum_enabled = false);
INSERT INTO unanalyzed_scratch SELECT g FROM generate_series(1, 200) g;
ALTER TABLE small_scratch OWNER TO dbg_owner;
ALTER TABLE big_scratch OWNER TO dbg_owner;
ALTER TABLE unanalyzed_scratch OWNER TO dbg_owner;
