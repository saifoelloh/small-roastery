-- +goose Up
CREATE TABLE products (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug           text NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    name           text NOT NULL CHECK (btrim(name) <> ''),
    description    text NOT NULL DEFAULT '',
    type           text NOT NULL CHECK (type IN ('FILTER', 'ESPRESSO')),
    series         text NOT NULL CHECK (series IN ('DAILY', 'LIMITED')),
    origin         text NOT NULL DEFAULT '',
    process        text NOT NULL DEFAULT '',
    roast_level    text NOT NULL DEFAULT '',
    tasting_notes  text NOT NULL DEFAULT '',
    brew_recipe    text NOT NULL DEFAULT '',
    rest_days_hint integer CHECK (rest_days_hint >= 0),
    image_paths    text[] NOT NULL DEFAULT '{}',
    is_archived    boolean NOT NULL DEFAULT false,
    is_active      boolean NOT NULL DEFAULT true,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE product_variants (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    product_id uuid NOT NULL REFERENCES products (id),
    sku        text NOT NULL UNIQUE,
    weight_g   integer NOT NULL CHECK (weight_g > 0),
    price_idr  bigint NOT NULL CHECK (price_idr >= 0),
    is_active  boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (product_id, weight_g)
);

CREATE TABLE settings (
    key        text PRIMARY KEY,
    value      jsonb NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE audit_logs (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    actor      text NOT NULL,
    action     text NOT NULL,
    entity     text NOT NULL,
    entity_id  text,
    before     jsonb,
    after      jsonb,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE admin_users (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email               text NOT NULL UNIQUE CHECK (email = lower(btrim(email)) AND email <> ''),
    password_hash       text NOT NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    password_changed_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE admin_sessions (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    admin_id     uuid NOT NULL REFERENCES admin_users (id) ON DELETE CASCADE,
    token_hash   bytea NOT NULL UNIQUE,
    csrf_token   text NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL,
    last_seen_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX admin_sessions_admin_id_idx ON admin_sessions (admin_id);

-- +goose Down
DROP TABLE admin_sessions;
DROP TABLE admin_users;
DROP TABLE audit_logs;
DROP TABLE settings;
DROP TABLE product_variants;
DROP TABLE products;
