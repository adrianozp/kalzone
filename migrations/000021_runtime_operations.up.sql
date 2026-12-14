CREATE TABLE runtime_operations (
    id CHAR(36) NOT NULL PRIMARY KEY,
    service_id CHAR(36) NOT NULL,
    environment VARCHAR(32) NOT NULL,
    workload VARCHAR(128) NOT NULL,
    kind VARCHAR(16) NOT NULL,
    cpu_millis INT NULL,
    memory_mb INT NULL,
    status VARCHAR(16) NOT NULL,
    agent VARCHAR(128) NOT NULL DEFAULT '',
    error TEXT NOT NULL,
    actor_id VARCHAR(64) NOT NULL DEFAULT '',
    token_id VARCHAR(64) NOT NULL DEFAULT '',
    created_at DATETIME(3) NOT NULL,
    finished_at DATETIME(3) NULL,
    KEY runtime_operations_status (status, created_at),
    KEY runtime_operations_service (service_id, environment, created_at)
);
