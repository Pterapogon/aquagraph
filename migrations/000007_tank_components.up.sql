CREATE TABLE tank_components (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    tank_id BIGINT NOT NULL,
    category ENUM('equipment', 'livestock', 'plant', 'coral', 'hardscape') NOT NULL,
    name VARCHAR(100) NOT NULL,
    memo VARCHAR(1000) NOT NULL,
    FOREIGN KEY (tank_id) REFERENCES tanks(id)
) DEFAULT CHARACTER SET utf8mb4;

CREATE TABLE tank_component_changes (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    tank_id BIGINT NOT NULL,
    component_id BIGINT NOT NULL,
    action ENUM('added', 'updated', 'removed') NOT NULL,
    before_snapshot JSON,
    after_snapshot JSON,
    changed_at DATETIME(6) NOT NULL DEFAULT (UTC_TIMESTAMP(6)),
    FOREIGN KEY (tank_id) REFERENCES tanks(id),
    INDEX (tank_id, changed_at, id)
) DEFAULT CHARACTER SET utf8mb4;
