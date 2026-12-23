-- +goose Up

CREATE TABLE clients (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name                text NOT NULL UNIQUE,
    requests_per_minute integer NOT NULL DEFAULT 60 CHECK (requests_per_minute > 0),
    is_active           boolean NOT NULL DEFAULT true,
    created_at          timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE api_keys (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    client_id  uuid NOT NULL REFERENCES clients ON DELETE CASCADE,
    key_hash   bytea NOT NULL UNIQUE,
    prefix     text NOT NULL,
    scopes     text[] NOT NULL CHECK (
        cardinality(scopes) > 0 AND scopes <@ ARRAY['check', 'review', 'configure', 'admin']),
    revoked_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX api_keys_client_id_idx ON api_keys (client_id);

CREATE TABLE thresholds (
    client_id uuid NOT NULL REFERENCES clients ON DELETE CASCADE,
    category  text NOT NULL,
    review_at real NOT NULL CHECK (review_at BETWEEN 0 AND 1),
    reject_at real NOT NULL CHECK (reject_at BETWEEN 0 AND 1),
    PRIMARY KEY (client_id, category),
    CHECK (review_at <= reject_at)
);

CREATE TABLE rules (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    client_id  uuid NOT NULL REFERENCES clients ON DELETE CASCADE,
    kind       text NOT NULL CHECK (kind IN ('stop_word', 'max_links', 'max_length')),
    value      text NOT NULL,
    action     text NOT NULL CHECK (action IN ('review', 'reject')),
    is_enabled boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (client_id, kind, value)
);

CREATE TABLE checks (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    client_id       uuid NOT NULL REFERENCES clients ON DELETE CASCADE,
    idempotency_key text NOT NULL,
    reference       text,
    verdict         text NOT NULL CHECK (verdict IN ('allow', 'review', 'reject')),
    created_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (client_id, idempotency_key)
);
CREATE INDEX checks_client_created_idx ON checks (client_id, created_at DESC);
CREATE INDEX checks_review_idx ON checks (client_id, created_at) WHERE verdict = 'review';

CREATE TABLE check_items (
    check_id  uuid NOT NULL REFERENCES checks ON DELETE CASCADE,
    position  smallint NOT NULL CHECK (position >= 0),
    label     text NOT NULL DEFAULT '',
    kind      text NOT NULL CHECK (kind IN ('text', 'image')),
    body      text,
    image_key text,
    PRIMARY KEY (check_id, position),
    CHECK ((kind = 'text' AND body IS NOT NULL AND image_key IS NULL)
        OR (kind = 'image' AND image_key IS NOT NULL AND body IS NULL))
);

CREATE TABLE findings (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    check_id      uuid NOT NULL,
    item_position smallint NOT NULL,
    analyzer      text NOT NULL,
    category      text NOT NULL,
    confidence    real NOT NULL CHECK (confidence BETWEEN 0 AND 1),
    explanation   text NOT NULL DEFAULT '',
    rule_id       uuid REFERENCES rules ON DELETE SET NULL,
    FOREIGN KEY (check_id, item_position) REFERENCES check_items ON DELETE CASCADE
);
CREATE INDEX findings_check_id_idx ON findings (check_id);

CREATE TABLE decisions (
    check_id      uuid PRIMARY KEY REFERENCES checks ON DELETE CASCADE,
    outcome       text NOT NULL CHECK (outcome IN ('allow', 'reject')),
    reason        text NOT NULL CHECK (char_length(reason) BETWEEN 1 AND 1000),
    moderator_ref text NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE decisions, findings, check_items, checks, rules, thresholds, api_keys, clients;
