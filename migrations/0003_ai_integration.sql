CREATE TABLE IF NOT EXISTS access_tokens (
 id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
 owner_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 name VARCHAR(80) NOT NULL,
 scopes VARCHAR(255) CHARACTER SET ascii NOT NULL,
 verifier CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 created_at DATETIME(6) NOT NULL,
 expires_at DATETIME(6) NOT NULL,
 revoked_at DATETIME(6),
 last_used_at DATETIME(6),
 last_version VARCHAR(8) CHARACTER SET ascii NOT NULL DEFAULT '',
 INDEX(owner_id, revoked_at, expires_at),
 FOREIGN KEY(owner_id) REFERENCES users(id)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS access_token_events (
 id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
 token_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 owner_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 created_at DATETIME(6) NOT NULL,
 method VARCHAR(12) CHARACTER SET ascii NOT NULL,
 route VARCHAR(100) CHARACTER SET ascii NOT NULL,
 scope VARCHAR(32) CHARACTER SET ascii NOT NULL,
 result VARCHAR(40) CHARACTER SET ascii NOT NULL,
 request_id VARCHAR(32) CHARACTER SET ascii NOT NULL,
 duration_ms BIGINT UNSIGNED NOT NULL,
 INDEX(token_id, created_at, id),
 FOREIGN KEY(token_id) REFERENCES access_tokens(id),
 FOREIGN KEY(owner_id) REFERENCES users(id)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS agent_writes (
 owner_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 operation VARCHAR(48) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 key_hash CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 request_hash CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 result JSON,
 created_at DATETIME(6) NOT NULL,
 PRIMARY KEY(owner_id, operation, key_hash),
 FOREIGN KEY(owner_id) REFERENCES users(id)
) ENGINE=InnoDB;

ALTER TABLE notices MODIFY booking_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NULL;
