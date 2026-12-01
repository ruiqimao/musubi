CREATE TABLE auth_state (
	id                   INTEGER PRIMARY KEY CHECK (id = 1),
	password_hash_digest BLOB NOT NULL
);

INSERT INTO auth_state (id, password_hash_digest) VALUES (1, x'');

CREATE TABLE sessions (
	id                    TEXT PRIMARY KEY,
	expires_at            INTEGER NOT NULL,
	refresh_hash          BLOB NOT NULL UNIQUE,
	-- Accepted once more while pending_access_hash is set, in case the client
	-- missed the last refresh response. Presented later, it revokes the session.
	previous_refresh_hash BLOB UNIQUE,
	-- The access token from the last refresh, until the client uses it or the
	-- new refresh token.
	pending_access_hash   BLOB
);

CREATE TABLE access_tokens (
	hash       BLOB PRIMARY KEY,
	session_id TEXT NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
	expires_at INTEGER NOT NULL
);

CREATE INDEX access_tokens_session ON access_tokens (session_id);

CREATE TABLE id_map (
	source_id   TEXT NOT NULL,
	kind        TEXT NOT NULL,
	upstream_id TEXT NOT NULL,
	local_id    TEXT NOT NULL UNIQUE,
	PRIMARY KEY (source_id, kind, upstream_id)
);

CREATE TABLE catalogs (
	id          TEXT PRIMARY KEY,
	source_id   TEXT NOT NULL,
	upstream_id TEXT NOT NULL,
	title       TEXT NOT NULL,
	data        BLOB NOT NULL,
	seq         INTEGER NOT NULL,
	UNIQUE (source_id, upstream_id)
);

CREATE TABLE series (
	id                  TEXT PRIMARY KEY,
	source_id           TEXT NOT NULL,
	catalog_upstream_id TEXT NOT NULL,
	data                BLOB NOT NULL,
	seq                 INTEGER NOT NULL
);

CREATE TABLE chapters (
	id        TEXT PRIMARY KEY,
	series_id TEXT NOT NULL REFERENCES series (id) ON DELETE CASCADE,
	sort_key  REAL NOT NULL,
	added_at  INTEGER NOT NULL,
	data      BLOB NOT NULL,
	seq       INTEGER NOT NULL
);

CREATE INDEX chapters_series_id ON chapters (series_id, sort_key);

CREATE TABLE library_entries (
	series_id TEXT PRIMARY KEY REFERENCES series (id) ON DELETE CASCADE,
	added_at  INTEGER NOT NULL,
	added_seq INTEGER NOT NULL,
	seq       INTEGER NOT NULL
);

CREATE TABLE categories (
	id         TEXT PRIMARY KEY,
	name       TEXT NOT NULL,
	sort_order INTEGER NOT NULL,
	seq        INTEGER NOT NULL
);

CREATE INDEX categories_sort_order ON categories (sort_order);

CREATE TABLE library_entry_categories (
	series_id   TEXT NOT NULL REFERENCES library_entries (series_id) ON DELETE CASCADE,
	category_id TEXT NOT NULL REFERENCES categories (id) ON DELETE CASCADE,
	PRIMARY KEY (series_id, category_id)
);

CREATE INDEX library_entry_categories_category_id ON library_entry_categories (category_id);

CREATE TABLE chapter_states (
	chapter_id      TEXT PRIMARY KEY REFERENCES chapters (id) ON DELETE CASCADE,
	read            BOOLEAN NOT NULL,
	bookmarked      BOOLEAN NOT NULL,
	last_page_index INTEGER NOT NULL,
	last_read_at    INTEGER NOT NULL,
	seq             INTEGER NOT NULL
);

CREATE TABLE history (
	chapter_id TEXT PRIMARY KEY REFERENCES chapters (id) ON DELETE CASCADE,
	read_at    INTEGER NOT NULL
);

CREATE INDEX history_read_at ON history (read_at, chapter_id);

CREATE TABLE download_tokens (
	token_hash BLOB PRIMARY KEY,
	chapter_id TEXT NOT NULL REFERENCES chapters (id) ON DELETE CASCADE,
	expires_at INTEGER NOT NULL
);

CREATE TABLE tombstones (
	id        TEXT PRIMARY KEY,
	kind      TEXT NOT NULL CHECK (kind IN ('catalog', 'category', 'series', 'chapter')),
	series_id TEXT NOT NULL DEFAULT '',
	seq       INTEGER NOT NULL,
	CHECK ((kind = 'chapter') = (series_id != ''))
);

CREATE INDEX tombstones_seq ON tombstones (seq);

CREATE TABLE sync_state (
	id      INTEGER PRIMARY KEY CHECK (id = 1),
	epoch   TEXT NOT NULL,
	seq     INTEGER NOT NULL,
	min_seq INTEGER NOT NULL DEFAULT 0
);

INSERT INTO sync_state (id, epoch, seq) VALUES (1, lower(hex(randomblob(8))), 0);

CREATE TABLE library_refresh (
	id        INTEGER PRIMARY KEY CHECK (id = 1),
	running   BOOLEAN NOT NULL,
	processed INTEGER NOT NULL,
	total     INTEGER NOT NULL,
	seq       INTEGER NOT NULL,
	started   INTEGER NOT NULL
);

INSERT INTO library_refresh (id, running, processed, total, seq, started)
VALUES (1, FALSE, 0, 0, 0, 0);
