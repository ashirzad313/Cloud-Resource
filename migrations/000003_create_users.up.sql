-- Users are independent of VM ownership until the authorization step.
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email VARCHAR(254) NOT NULL,
    password_hash TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT users_email_unique UNIQUE (email),
    CONSTRAINT users_email_normalized CHECK (
        email = lower(btrim(email)) AND length(email) > 0
    ),
    CONSTRAINT users_password_hash_not_blank CHECK (length(password_hash) > 0)
);
