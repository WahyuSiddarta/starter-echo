CREATE TABLE users (
    user_id uuid PRIMARY KEY,
    email text NOT NULL CONSTRAINT users_email_key UNIQUE,
    password_salt bytea NOT NULL CHECK (octet_length(password_salt) = 16),
    password_hash bytea NOT NULL CHECK (octet_length(password_hash) = 32),
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT users_user_id_v7 CHECK (
        substring(user_id::text from 15 for 1) = '7'
        AND substring(user_id::text from 20 for 1) IN ('8', '9', 'a', 'b')
    )
);
