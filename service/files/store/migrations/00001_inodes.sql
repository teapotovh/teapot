-- +brant Up
CREATE TABLE inodes (
  uid BIGINT NOT NULL,
  node_id BIGINT NOT NULL,
  revision BIGINT NOT NULL,
  parent_id BIGINT NOT NULL,
  name TEXT NOT NULL,
  kind SMALLINT NOT NULL,
  ref TEXT NOT NULL,
  hash TEXT NOT NULL,
  size BIGINT NOT NULL,
  mtime TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (uid, node_id),
  UNIQUE (uid, parent_id, name)
);

CREATE TABLE revisions (
  uid BIGINT PRIMARY KEY,
  value BIGINT NOT NULL
);

-- +brant Down
DROP TABLE inodes;
DROP TABLE revisions;
