CREATE TABLE growth_records (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    tank_id BIGINT NOT NULL,
    photographed_on DATE NOT NULL,
    comment VARCHAR(1000) NOT NULL,
    photo_key VARCHAR(80) NOT NULL UNIQUE,
    photo_content_type VARCHAR(32) NOT NULL,
    FOREIGN KEY (tank_id) REFERENCES tanks(id),
    INDEX (tank_id, photographed_on, id)
) DEFAULT CHARACTER SET utf8mb4;
