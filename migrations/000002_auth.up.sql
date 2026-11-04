-- Auth: password on "user", email challenges, keep tag.pin_hash usable on GENERATED.

ALTER TABLE "user"
  ADD COLUMN password_hash varchar(255),
  ADD COLUMN email_verified_at timestamptz;

-- Rows created before auth (tests/seed) cannot log in until they re-register.
UPDATE "user" SET password_hash = '!' WHERE password_hash IS NULL;

ALTER TABLE "user"
  ALTER COLUMN password_hash SET NOT NULL;

CREATE TABLE email_challenge (
  id          uuid         PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id     uuid         NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
  purpose     varchar(40)  NOT NULL
              CHECK (purpose IN ('email_verify', 'password_change')),
  code_hash   varchar(255) NOT NULL,
  expires_at  timestamptz  NOT NULL,
  consumed_at timestamptz,
  created_at  timestamptz  NOT NULL DEFAULT now()
);

CREATE INDEX email_challenge_user_purpose_idx
  ON email_challenge (user_id, purpose);
