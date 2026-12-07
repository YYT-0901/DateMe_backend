CREATE TABLE IF NOT EXISTS push_devices (
 id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
 user_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 platform VARCHAR(16) CHARACTER SET ascii NOT NULL,
 token_hash CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL UNIQUE,
 token VARCHAR(512) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 created_at DATETIME(6) NOT NULL,
 updated_at DATETIME(6) NOT NULL,
 INDEX(user_id, platform),
 FOREIGN KEY(user_id) REFERENCES users(id),
 CHECK(platform IN ('android', 'ios'))
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS push_tasks (
 id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
 user_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 event VARCHAR(32) CHARACTER SET ascii NOT NULL,
 title VARCHAR(200) NOT NULL,
 body TEXT NOT NULL,
 route VARCHAR(32) CHARACTER SET ascii NOT NULL DEFAULT 'messages',
 booking_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin,
 invitation_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin,
 notice_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin,
 state VARCHAR(16) CHARACTER SET ascii NOT NULL,
 attempts INT NOT NULL DEFAULT 0,
 next_at DATETIME(6) NOT NULL,
 lease_until DATETIME(6),
 last_error VARCHAR(64) NOT NULL DEFAULT '',
 created_at DATETIME(6) NOT NULL,
 INDEX(state, next_at),
 INDEX(user_id, created_at),
 FOREIGN KEY(user_id) REFERENCES users(id),
 CHECK(state IN ('pending','sending','sent','failed','skipped'))
) ENGINE=InnoDB;
