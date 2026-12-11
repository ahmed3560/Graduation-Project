-- Undo 000002_identity. Tables go first, newest-dependent first, because a
-- table cannot be dropped while another table still points at it. The enum
-- types go last, once no column uses them. Afterwards the database is back
-- to version 1: only the citext extension.
DROP TABLE IF EXISTS supplier_settings;
DROP TABLE IF EXISTS rep_assignments;
DROP TABLE IF EXISTS memberships;
DROP TABLE IF EXISTS organizations;
DROP TABLE IF EXISTS users;

DROP TYPE IF EXISTS payment_method;
DROP TYPE IF EXISTS member_role;
DROP TYPE IF EXISTS org_status;
DROP TYPE IF EXISTS org_kind;
DROP TYPE IF EXISTS user_status;
