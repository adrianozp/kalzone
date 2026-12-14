UPDATE config_revisions SET spec = JSON_SET(spec, '$.cpu_millis', 0) WHERE JSON_EXTRACT(spec, '$.cpu_millis') = 250;
