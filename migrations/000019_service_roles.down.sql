ALTER TABLE audit_events DROP KEY audit_events_service, DROP COLUMN service_id;
ALTER TABLE account_links DROP COLUMN service_id;
DROP TABLE service_roles;
