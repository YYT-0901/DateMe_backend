CREATE TABLE IF NOT EXISTS oauth_logins (
 id VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
 browser_hash VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 nonce VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 pkce_verifier VARCHAR(128) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 expires_at DATETIME(6) NOT NULL,
 created_at DATETIME(6) NOT NULL,
 INDEX(expires_at)
) ENGINE=InnoDB;
CREATE TABLE IF NOT EXISTS oauth_identities (
 id VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
 user_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 issuer_id VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 created_at DATETIME(6) NOT NULL,
 UNIQUE(user_id, issuer_id),
 FOREIGN KEY(user_id) REFERENCES users(id)
) ENGINE=InnoDB;
