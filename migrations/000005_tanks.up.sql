CREATE TABLE tanks (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    owner_id BIGINT UNSIGNED NOT NULL,
    name VARCHAR(100) NOT NULL,
    description VARCHAR(1000) NOT NULL,
    water_type ENUM('freshwater', 'saltwater') NOT NULL,
    started_on DATE NOT NULL,
    width_cm DECIMAL(7,2),
    depth_cm DECIMAL(7,2),
    height_cm DECIMAL(7,2),
    visibility ENUM('private', 'public') NOT NULL DEFAULT 'private',
    FOREIGN KEY (owner_id) REFERENCES accounts(id),
    CONSTRAINT tank_size_all_or_none CHECK (
        (width_cm IS NULL AND depth_cm IS NULL AND height_cm IS NULL) OR
        (width_cm IS NOT NULL AND depth_cm IS NOT NULL AND height_cm IS NOT NULL
            AND width_cm > 0 AND depth_cm > 0 AND height_cm > 0)
    )
) DEFAULT CHARACTER SET utf8mb4;
