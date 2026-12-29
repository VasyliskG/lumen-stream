-- +goose Up
-- NULL until the owner of the address opens the link from a letter. The accounts that
-- exist now count as confirmed: the default fills them and goes away at once.
ALTER TABLE users ADD COLUMN email_confirmed_at timestamptz DEFAULT now();
-- squawk-ignore ban-drop-default
ALTER TABLE users ALTER COLUMN email_confirmed_at DROP DEFAULT;

-- The list of sessions needs a name that is not a secret and not its hash.
-- squawk-ignore adding-field-with-default
ALTER TABLE sessions ADD COLUMN id uuid NOT NULL DEFAULT gen_random_uuid();
CREATE UNIQUE INDEX sessions_id_key ON sessions (id);
ALTER TABLE sessions ADD COLUMN last_active_at timestamptz NOT NULL DEFAULT now();
UPDATE sessions SET last_active_at = created_at;

-- Devices that have signed in before. The others cause a letter to the owner.
CREATE TABLE known_devices (
    user_id    uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    key_hash   bytea NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, key_hash)
);

CREATE TABLE letters (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    -- NULL when somebody asks to reset the password of an unknown address: the answer
    -- must take the same work and time as for a known one.
    user_id         uuid REFERENCES users ON DELETE CASCADE,
    kind            text NOT NULL CHECK (kind IN (
        'confirm_email', 'reset_password', 'password_changed', 'new_device')),
    device_name     text,
    -- Only while the link from the letter works.
    link_hash       bytea UNIQUE,
    link_expires_at timestamptz,
    -- A process is sending the letter now.
    claimed_at      timestamptz,
    -- The letter is sent, or it is not needed any more.
    done_at         timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX letters_user_id_idx ON letters (user_id);
CREATE INDEX letters_created_at_idx ON letters (created_at);

-- +goose Down
DROP TABLE letters;
DROP TABLE known_devices;
ALTER TABLE sessions DROP COLUMN last_active_at;
ALTER TABLE sessions DROP COLUMN id;
ALTER TABLE users DROP COLUMN email_confirmed_at;
