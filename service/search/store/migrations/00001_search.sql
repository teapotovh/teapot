-- +brant Up
CREATE EXTENSION IF NOT EXISTS vector;

CREATE TABLE documents (
  service SMALLINT NOT NULL,
  id TEXT NOT NULL CHECK (octet_length(id) <= 255),
  version TEXT NOT NULL,
  properties JSONB NOT NULL DEFAULT '{}'::jsonb,
  ref JSONB NOT NULL DEFAULT '{}'::jsonb,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (service, id)
);

CREATE INDEX documents_properties_idx ON documents USING gin (properties);

CREATE TABLE chunks (
  service SMALLINT NOT NULL,
  id TEXT NOT NULL,
  ordinal INT NOT NULL,
  text TEXT NOT NULL,
  embedding vector(384) NOT NULL,
  position JSONB NOT NULL DEFAULT '{}'::jsonb,
  PRIMARY KEY (service, id, ordinal),
  FOREIGN KEY (service, id) REFERENCES documents (service, id) ON DELETE CASCADE
);

CREATE INDEX chunks_embedding_idx ON chunks USING hnsw (embedding vector_cosine_ops);

-- +brant Down
DROP TABLE chunks;
DROP TABLE documents;
DROP EXTENSION IF EXISTS vector;
