-- 0001_init: users, tokens, catalogue, storage, stock ledger, balances, audit.

CREATE TABLE users (
    id                    BIGSERIAL PRIMARY KEY,
    phone_e164            TEXT        NOT NULL UNIQUE,
    name                  TEXT        NOT NULL,
    role                  TEXT        NOT NULL CHECK (role IN ('ADMIN', 'USER')),
    status                TEXT        NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'DISABLED')),
    password_hash         TEXT        NOT NULL,
    must_change_password  BOOLEAN     NOT NULL DEFAULT TRUE,
    failed_attempts       INT         NOT NULL DEFAULT 0,
    locked_until          TIMESTAMPTZ,
    password_changed_at   TIMESTAMPTZ,
    last_login_at         TIMESTAMPTZ,
    created_by            BIGINT      REFERENCES users(id),
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE refresh_tokens (
    id           UUID        PRIMARY KEY,
    user_id      BIGINT      NOT NULL REFERENCES users(id),
    token_hash   BYTEA       NOT NULL UNIQUE,
    device_id    TEXT        NOT NULL,
    expires_at   TIMESTAMPTZ NOT NULL,
    revoked_at   TIMESTAMPTZ,
    replaced_by  UUID,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX refresh_tokens_user_idx ON refresh_tokens (user_id) WHERE revoked_at IS NULL;

CREATE TABLE items (
    id          BIGSERIAL PRIMARY KEY,
    name        TEXT        NOT NULL,
    unit        TEXT        NOT NULL DEFAULT 'pcs',
    active      BOOLEAN     NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX items_name_uq ON items (lower(name));

CREATE TABLE item_types (
    id          BIGSERIAL PRIMARY KEY,
    item_id     BIGINT      NOT NULL REFERENCES items(id),
    name        TEXT        NOT NULL,
    active      BOOLEAN     NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX item_types_name_uq ON item_types (item_id, lower(name));

CREATE TABLE storage_columns (
    id          BIGSERIAL PRIMARY KEY,
    code        TEXT        NOT NULL,
    name        TEXT        NOT NULL,
    position    INT         NOT NULL,
    active      BOOLEAN     NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX storage_columns_code_uq ON storage_columns (upper(code));

CREATE TABLE storage_boxes (
    id          BIGSERIAL PRIMARY KEY,
    column_id   BIGINT      NOT NULL REFERENCES storage_columns(id),
    row_no      INT         NOT NULL CHECK (row_no > 0),
    code        TEXT        NOT NULL UNIQUE,
    active      BOOLEAN     NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (column_id, row_no)
);

CREATE TABLE stock_entries (
    id                 UUID        PRIMARY KEY,
    entry_date         DATE        NOT NULL,
    item_type_id       BIGINT      NOT NULL REFERENCES item_types(id),
    box_id             BIGINT      NOT NULL REFERENCES storage_boxes(id),
    direction          TEXT        NOT NULL CHECK (direction IN ('IN', 'OUT')),
    quantity           INT         NOT NULL CHECK (quantity > 0),
    note               TEXT,
    client_request_id  UUID        NOT NULL UNIQUE,
    created_by         BIGINT      NOT NULL REFERENCES users(id),
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by         BIGINT      REFERENCES users(id),
    updated_at         TIMESTAMPTZ,
    deleted_by         BIGINT      REFERENCES users(id),
    deleted_at         TIMESTAMPTZ
);
CREATE INDEX stock_entries_date_idx ON stock_entries (entry_date) WHERE deleted_at IS NULL;
CREATE INDEX stock_entries_type_box_date_idx ON stock_entries (item_type_id, box_id, entry_date) WHERE deleted_at IS NULL;
CREATE INDEX stock_entries_created_idx ON stock_entries (created_at DESC, id DESC);

CREATE TABLE stock_balances (
    item_type_id  BIGINT      NOT NULL REFERENCES item_types(id),
    box_id        BIGINT      NOT NULL REFERENCES storage_boxes(id),
    quantity      INT         NOT NULL CHECK (quantity >= 0),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (item_type_id, box_id)
);
CREATE INDEX stock_balances_box_idx ON stock_balances (box_id);

CREATE TABLE audit_log (
    id          BIGSERIAL PRIMARY KEY,
    actor_id    BIGINT      REFERENCES users(id),
    action      TEXT        NOT NULL,
    entity      TEXT        NOT NULL,
    entity_id   TEXT        NOT NULL,
    before      JSONB,
    after       JSONB,
    at          TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX audit_log_entity_idx ON audit_log (entity, entity_id);
CREATE INDEX audit_log_at_idx ON audit_log (at DESC);
