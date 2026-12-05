-- +brant Up
CREATE TABLE mailboxes (
  id UUID PRIMARY KEY,
  owner TEXT NOT NULL,
  name TEXT NOT NULL,
  uid_validity BIGINT NOT NULL,
  uid_next BIGINT NOT NULL DEFAULT 1,
  change_seq BIGINT NOT NULL DEFAULT 0,
  highest_mod_seq BIGINT NOT NULL DEFAULT 0,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  deleted_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX mailboxes_owner_name_idx
  ON mailboxes (owner, name)
  WHERE deleted_at IS NULL;

-- +brant Down
DROP TABLE mailboxes;
