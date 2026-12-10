ALTER TABLE oauth_logins ADD COLUMN client_mode VARCHAR(16) CHARACTER SET ascii NOT NULL DEFAULT 'web';
ALTER TABLE oauth_logins ADD COLUMN app_challenge VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '';
CREATE TABLE IF NOT EXISTS oauth_handoffs (
 id VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
 app_challenge VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 kind VARCHAR(16) CHARACTER SET ascii NOT NULL,
 user_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
 identity_id VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
 issuer_id VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
 email VARCHAR(254) COLLATE utf8mb4_bin NOT NULL DEFAULT '',
 expires_at DATETIME(6) NOT NULL,
 created_at DATETIME(6) NOT NULL,
 INDEX(expires_at),
 CHECK(kind IN ('session', 'register'))
) ENGINE=InnoDB;
