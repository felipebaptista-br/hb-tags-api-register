-- Public password reset uses its own one-time code, separate from a logged-in change.

ALTER TABLE email_challenge DROP CONSTRAINT IF EXISTS email_challenge_purpose_check;

ALTER TABLE email_challenge
  ADD CONSTRAINT email_challenge_purpose_check
  CHECK (purpose IN ('email_verify', 'password_change', 'password_reset'));
