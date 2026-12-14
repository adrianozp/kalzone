CREATE TABLE incidents (
    id CHAR(36) NOT NULL PRIMARY KEY,
    service_id CHAR(36) NOT NULL,
    environment VARCHAR(32) NOT NULL,
    alert VARCHAR(255) NOT NULL,
    services TEXT NOT NULL,
    status VARCHAR(16) NOT NULL,
    report TEXT NOT NULL,
    actions TEXT NOT NULL,
    token_id VARCHAR(64) NOT NULL DEFAULT '',
    started_at DATETIME(3) NOT NULL,
    ended_at DATETIME(3) NULL,
    KEY incidents_service (service_id, started_at),
    KEY incidents_status (status, started_at)
);
