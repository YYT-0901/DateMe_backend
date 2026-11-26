CREATE TABLE IF NOT EXISTS users (
 id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
 email VARCHAR(254) COLLATE utf8mb4_bin NOT NULL UNIQUE,
 name VARCHAR(80) NOT NULL,
 password_hash VARCHAR(256) NOT NULL,
 timezone VARCHAR(64) NOT NULL,
 default_public_name BOOLEAN NOT NULL DEFAULT FALSE,
 created_at DATETIME(6) NOT NULL
) ENGINE=InnoDB;
CREATE TABLE IF NOT EXISTS sessions (
 id VARCHAR(64) CHARACTER SET ascii PRIMARY KEY,
 user_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 csrf VARCHAR(64) CHARACTER SET ascii NOT NULL,
 expires_at DATETIME(6) NOT NULL,
 INDEX(expires_at), FOREIGN KEY(user_id) REFERENCES users(id)
) ENGINE=InnoDB;
CREATE TABLE IF NOT EXISTS verifications (
 id VARCHAR(64) CHARACTER SET ascii PRIMARY KEY,
 email VARCHAR(254) COLLATE utf8mb4_bin NOT NULL,
 purpose VARCHAR(16) NOT NULL,
 code_hash VARCHAR(64) CHARACTER SET ascii NOT NULL,
 attempts INT NOT NULL DEFAULT 0,
 consumed BOOLEAN NOT NULL DEFAULT FALSE,
 expires_at DATETIME(6) NOT NULL,
 created_at DATETIME(6) NOT NULL,
 INDEX(email, purpose, created_at)
) ENGINE=InnoDB;
CREATE TABLE IF NOT EXISTS auth_buckets (
 id VARCHAR(64) CHARACTER SET ascii PRIMARY KEY,
 window_start DATETIME(6) NOT NULL,
 last_at DATETIME(6) NOT NULL,
 count INT NOT NULL DEFAULT 0
) ENGINE=InnoDB;
CREATE TABLE IF NOT EXISTS friendships (
 user_a VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 user_b VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 created_at DATETIME(6) NOT NULL,
 PRIMARY KEY(user_a,user_b), FOREIGN KEY(user_a) REFERENCES users(id), FOREIGN KEY(user_b) REFERENCES users(id),
 CHECK(user_a < user_b)
) ENGINE=InnoDB;
CREATE TABLE IF NOT EXISTS invitations (
 id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
 from_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 to_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 status VARCHAR(16) NOT NULL,
 active_key VARCHAR(65) CHARACTER SET ascii UNIQUE,
 created_at DATETIME(6) NOT NULL,
 INDEX(from_id,created_at), INDEX(to_id,created_at),
 FOREIGN KEY(from_id) REFERENCES users(id), FOREIGN KEY(to_id) REFERENCES users(id),
 CHECK(from_id <> to_id), CHECK(status IN ('pending','accepted','rejected'))
) ENGINE=InnoDB;
CREATE TABLE IF NOT EXISTS availabilities (
 id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
 owner_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 starts_at DATETIME(6) NOT NULL, ends_at DATETIME(6) NOT NULL,
 INDEX(owner_id,starts_at,ends_at), FOREIGN KEY(owner_id) REFERENCES users(id), CHECK(ends_at > starts_at)
) ENGINE=InnoDB;
CREATE TABLE IF NOT EXISTS bookings (
 id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
 owner_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 requester_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 title VARCHAR(200) NOT NULL, place VARCHAR(500) NOT NULL DEFAULT '', notes TEXT NOT NULL,
 starts_at DATETIME(6) NOT NULL, ends_at DATETIME(6) NOT NULL,
 status VARCHAR(16) NOT NULL, reason VARCHAR(64) NOT NULL DEFAULT '',
 active_key VARCHAR(64) CHARACTER SET ascii UNIQUE,
 client_key VARCHAR(80) CHARACTER SET ascii NOT NULL,
 request_hash VARCHAR(64) CHARACTER SET ascii NOT NULL,
 created_at DATETIME(6) NOT NULL,
 UNIQUE(requester_id,client_key), INDEX(owner_id,status,starts_at), INDEX(requester_id,status,starts_at),
 FOREIGN KEY(owner_id) REFERENCES users(id), FOREIGN KEY(requester_id) REFERENCES users(id),
 CHECK(owner_id <> requester_id), CHECK(ends_at > starts_at),
 CHECK(status IN ('pending','confirmed','rejected','withdrawn','expired','cancelled'))
) ENGINE=InnoDB;
CREATE TABLE IF NOT EXISTS activities (
 id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
 booking_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin UNIQUE,
 owner_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 requester_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
 title VARCHAR(200) NOT NULL, place VARCHAR(500) NOT NULL DEFAULT '', notes TEXT NOT NULL,
 public_name VARCHAR(200) NOT NULL DEFAULT '', publish_name BOOLEAN NOT NULL DEFAULT FALSE,
 starts_at DATETIME(6) NOT NULL, ends_at DATETIME(6) NOT NULL,
 revision INT UNSIGNED NOT NULL DEFAULT 0,
 created_at DATETIME(6) NOT NULL,
 INDEX(owner_id,starts_at,ends_at), INDEX(requester_id,starts_at,ends_at),
 FOREIGN KEY(owner_id) REFERENCES users(id), FOREIGN KEY(booking_id) REFERENCES bookings(id),
 CHECK(ends_at > starts_at),
 CHECK((booking_id IS NULL AND requester_id = '') OR (booking_id IS NOT NULL AND requester_id <> '' AND owner_id <> requester_id))
) ENGINE=InnoDB;
CREATE TABLE IF NOT EXISTS activity_grants (
 activity_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 user_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 PRIMARY KEY(activity_id,user_id), FOREIGN KEY(activity_id) REFERENCES activities(id), FOREIGN KEY(user_id) REFERENCES users(id)
) ENGINE=InnoDB;
CREATE TABLE IF NOT EXISTS booking_versions (
 id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
 booking_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 number INT UNSIGNED NOT NULL, previous_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin,
 starts_at DATETIME(6) NOT NULL, ends_at DATETIME(6) NOT NULL,
 title VARCHAR(200) NOT NULL,
 approved_by VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 created_at DATETIME(6) NOT NULL,
 UNIQUE(booking_id,number), FOREIGN KEY(booking_id) REFERENCES bookings(id),
 FOREIGN KEY(previous_id) REFERENCES booking_versions(id), FOREIGN KEY(approved_by) REFERENCES users(id)
) ENGINE=InnoDB;
CREATE TABLE IF NOT EXISTS proposals (
 id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
 booking_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 kind VARCHAR(16) NOT NULL,
 from_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 to_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 status VARCHAR(16) NOT NULL,
 base INT UNSIGNED NOT NULL,
 starts_at DATETIME(6), ends_at DATETIME(6), reason VARCHAR(1000) NOT NULL DEFAULT '',
 active_key VARCHAR(32) CHARACTER SET ascii UNIQUE,
 created_at DATETIME(6) NOT NULL,
 INDEX(to_id,status), INDEX(booking_id,created_at),
 FOREIGN KEY(booking_id) REFERENCES bookings(id), FOREIGN KEY(from_id) REFERENCES users(id), FOREIGN KEY(to_id) REFERENCES users(id),
 CHECK(kind IN ('change','cancel')), CHECK(status IN ('pending','approved','rejected','expired'))
) ENGINE=InnoDB;
CREATE TABLE IF NOT EXISTS mail_tasks (
 id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
 to_email VARCHAR(254) NOT NULL, subject VARCHAR(200) NOT NULL, body TEXT NOT NULL,
 kind VARCHAR(16) NOT NULL, ref_id VARCHAR(64) NOT NULL, expected_status VARCHAR(16) NOT NULL DEFAULT '',
 state VARCHAR(16) NOT NULL, attempts INT NOT NULL DEFAULT 0,
 next_at DATETIME(6) NOT NULL, lease_until DATETIME(6), last_error VARCHAR(64) NOT NULL DEFAULT '',
 created_at DATETIME(6) NOT NULL,
 INDEX(state,next_at), CHECK(state IN ('pending','sending','sent','failed','skipped'))
) ENGINE=InnoDB;
CREATE TABLE IF NOT EXISTS notices (
 id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
 to_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 booking_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 title VARCHAR(200) NOT NULL, body TEXT NOT NULL, read_at DATETIME(6),
 mail_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 created_at DATETIME(6) NOT NULL,
 INDEX(to_id,created_at), FOREIGN KEY(to_id) REFERENCES users(id), FOREIGN KEY(booking_id) REFERENCES bookings(id), FOREIGN KEY(mail_id) REFERENCES mail_tasks(id)
) ENGINE=InnoDB;
