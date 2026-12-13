CREATE TABLE service_roles (
    service_id CHAR(36) NOT NULL,
    user_id CHAR(36) NOT NULL,
    role VARCHAR(16) NOT NULL,
    created_at DATETIME(3) NOT NULL,
    PRIMARY KEY (service_id, user_id),
    KEY service_roles_user (user_id)
);

INSERT INTO service_roles (service_id, user_id, role, created_at)
SELECT s.id, m.user_id, IF(m.role = 'maintainer', 'maintainer', 'dev'), m.created_at
FROM memberships m
JOIN services s ON s.owner_team_id = m.team_id;

ALTER TABLE services MODIFY owner_team_id CHAR(36) NULL;
ALTER TABLE queues MODIFY team_id CHAR(36) NOT NULL DEFAULT '';
ALTER TABLE change_requests MODIFY team_id CHAR(36) NOT NULL DEFAULT '';
ALTER TABLE `databases` MODIFY team_id CHAR(36) NOT NULL DEFAULT '';
ALTER TABLE crons MODIFY team_id CHAR(36) NOT NULL DEFAULT '';
ALTER TABLE access_tokens MODIFY team_ids JSON NOT NULL DEFAULT (JSON_ARRAY());

ALTER TABLE account_links ADD COLUMN service_id CHAR(36) NULL;

ALTER TABLE audit_events
    ADD COLUMN service_id CHAR(36) NOT NULL DEFAULT '',
    ADD KEY audit_events_service (service_id);

UPDATE audit_events SET service_id = target_id WHERE target_kind IN ('service', 'config');
UPDATE audit_events a JOIN releases r ON r.id = a.target_id SET a.service_id = r.service_id WHERE a.target_kind = 'release';
UPDATE audit_events a JOIN deployments d ON d.id = a.target_id SET a.service_id = d.service_id WHERE a.target_kind = 'deployment';
UPDATE audit_events a JOIN crons c ON c.id = a.target_id SET a.service_id = c.service_id WHERE a.target_kind = 'cron';
UPDATE audit_events a JOIN queues q ON q.id = a.target_id SET a.service_id = q.consumer_id WHERE a.target_kind = 'queue';
UPDATE audit_events a JOIN change_requests r ON r.id = a.target_id SET a.service_id = r.service_id WHERE a.target_kind = 'request';
