-- +brant Up
CREATE TABLE blobs (
  sha256 BYTEA PRIMARY KEY,
  etag TEXT NOT NULL,
  size BIGINT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +brant Down
DROP TABLE blobs;
