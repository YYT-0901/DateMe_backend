CREATE TABLE IF NOT EXISTS oauth_registrations (
 id VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
 identity_id VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 issuer_id VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 email VARCHAR(254) COLLATE utf8mb4_bin NOT NULL,
 expires_at DATETIME(6) NOT NULL,
 INDEX(expires_at)
) ENGINE=InnoDB;
