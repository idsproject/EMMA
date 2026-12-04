-- Record River's main-line migrations 001..008 (applied by 000003..000010) in
-- River's own river_migration table, so that River's tooling (rivermigrate,
-- riverui) sees the schema as current and does not try to re-apply them.

INSERT INTO river_migration (line, version)
VALUES ('main', 1), ('main', 2), ('main', 3), ('main', 4),
       ('main', 5), ('main', 6), ('main', 7), ('main', 8)
ON CONFLICT (line, version) DO NOTHING;
