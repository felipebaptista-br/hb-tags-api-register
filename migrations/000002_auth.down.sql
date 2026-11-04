DROP TABLE IF EXISTS email_challenge;

ALTER TABLE "user"
  DROP COLUMN IF EXISTS email_verified_at,
  DROP COLUMN IF EXISTS password_hash;
