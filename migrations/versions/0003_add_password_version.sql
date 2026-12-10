-- Which hashing scheme made each password hash, so the scheme can change
-- without breaking existing logins. Existing rows used version 1.
ALTER TABLE users
    ADD COLUMN password_version smallint NOT NULL DEFAULT 1 CHECK (password_version > 0);
