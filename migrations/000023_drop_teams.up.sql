DROP TABLE memberships;
DROP TABLE teams;

ALTER TABLE services DROP INDEX services_owner_team_id, DROP COLUMN owner_team_id, DROP COLUMN simulated;
ALTER TABLE queues DROP INDEX queues_team, DROP COLUMN team_id;
ALTER TABLE crons DROP INDEX crons_team, DROP COLUMN team_id;
ALTER TABLE `databases` DROP INDEX databases_team, DROP COLUMN team_id;
ALTER TABLE audit_events DROP INDEX audit_events_team, DROP COLUMN team_id;
ALTER TABLE account_links DROP INDEX account_links_team, DROP COLUMN team_id;
ALTER TABLE change_requests DROP COLUMN team_id;
ALTER TABLE access_tokens DROP COLUMN team_ids;
ALTER TABLE users DROP COLUMN kind;

UPDATE access_tokens
SET scopes = JSON_REMOVE(scopes, JSON_UNQUOTE(JSON_SEARCH(scopes, 'one', 'teams:admin')))
WHERE JSON_SEARCH(scopes, 'one', 'teams:admin') IS NOT NULL;
