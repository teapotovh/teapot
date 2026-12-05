-- +brant Up
CREATE TABLE messages (
  mailbox UUID NOT NULL REFERENCES mailboxes(id) ON DELETE CASCADE,
  uid BIGINT NOT NULL,
  blob BYTEA NOT NULL REFERENCES blobs(sha256),
  flags TEXT[] NOT NULL DEFAULT '{}',
  internal_date TIMESTAMPTZ NOT NULL,
  size BIGINT NOT NULL,
  mod_seq BIGINT NOT NULL,
  change_seq BIGINT NOT NULL,
  expunged_at TIMESTAMPTZ,
  PRIMARY KEY (mailbox, uid)
);

CREATE INDEX messages_alive_idx
  ON messages (mailbox, uid)
  WHERE expunged_at IS NULL;

-- +brant Down
DROP TABLE messages;
