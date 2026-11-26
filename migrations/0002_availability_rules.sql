CREATE TABLE IF NOT EXISTS availability_rules (
 owner_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 day VARCHAR(10) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 closed BOOLEAN NOT NULL DEFAULT FALSE,
 start_minute INT NOT NULL DEFAULT 0,
 end_minute INT NOT NULL DEFAULT 0,
 PRIMARY KEY(owner_id,day), FOREIGN KEY(owner_id) REFERENCES users(id),
 CHECK(closed OR (start_minute >= 0 AND start_minute < end_minute AND end_minute <= 1440))
) ENGINE=InnoDB;
