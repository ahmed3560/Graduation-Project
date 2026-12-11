-- 000002_identity: the people, the organizations, and how they are connected.
-- IDs are UUIDv7 made in Go, not by the database, so no id has a DEFAULT.

-- Enum types: a column of one of these types can only hold the listed values.
-- The database refuses anything else, even a typo like 'Active'.
CREATE TYPE user_status    AS ENUM ('active', 'disabled');
CREATE TYPE org_kind       AS ENUM ('supplier', 'shop');
CREATE TYPE org_status     AS ENUM ('pending', 'active', 'suspended');
CREATE TYPE member_role    AS ENUM ('owner', 'staff', 'sales_rep');
-- payment_method lives here (not in the payments migration) because
-- supplier_settings below needs it.
CREATE TYPE payment_method AS ENUM ('cash_on_delivery', 'invoice', 'online');

-- users: one row per person who can log in.
CREATE TABLE users (
  id                uuid PRIMARY KEY,
  -- citext + UNIQUE: "Ali@x.com" and "ali@x.com" are the same address,
  -- so the second sign-up is refused.
  email             citext NOT NULL UNIQUE,
  password_hash     text NOT NULL,
  -- A name made only of spaces is not a name.
  first_name        text NOT NULL CONSTRAINT users_first_name_not_blank CHECK (length(btrim(first_name)) > 0),
  last_name         text NOT NULL CONSTRAINT users_last_name_not_blank  CHECK (length(btrim(last_name)) > 0),
  phone             text NOT NULL,
  is_platform_admin boolean NOT NULL DEFAULT false,
  status            user_status NOT NULL DEFAULT 'active',
  -- NULL means "not yet": not verified, terms not accepted.
  email_verified_at timestamptz,
  terms_accepted_at timestamptz,
  terms_version     text,
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now()
);

-- organizations: a supplier or a shop. New ones wait for admin approval.
CREATE TABLE organizations (
  id         uuid PRIMARY KEY,
  kind       org_kind NOT NULL,
  name       text NOT NULL CONSTRAINT organizations_name_not_blank CHECK (length(btrim(name)) > 0),
  phone      text NOT NULL,
  city       text NOT NULL,
  area       text NOT NULL,
  address    text NOT NULL,
  status     org_status NOT NULL DEFAULT 'pending',
  -- RESTRICT: a user who created an organization cannot simply be deleted,
  -- so we never lose track of who opened it.
  created_by uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  -- id is already unique, so (id, kind) is too. Naming the pair lets other
  -- tables point at it and so prove "this org really is a shop / a supplier".
  CONSTRAINT organizations_id_kind_key UNIQUE (id, kind)
);
-- Postgres does not index foreign keys by itself; this keeps
-- "orgs created by user X" and user deletes fast.
CREATE INDEX organizations_created_by_idx ON organizations (created_by);

-- memberships: which user belongs to which organization, and as what.
CREATE TABLE memberships (
  user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  org_id     uuid NOT NULL,
  -- A copy of the organization's kind. The foreign key below makes sure the
  -- copy is always correct, so the CHECK can trust it.
  org_kind   org_kind NOT NULL,
  role       member_role NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  -- One membership per user per organization.
  PRIMARY KEY (user_id, org_id),
  CONSTRAINT memberships_org_fkey FOREIGN KEY (org_id, org_kind)
    REFERENCES organizations (id, kind) ON DELETE CASCADE,
  -- Sales reps only exist inside suppliers. A shop cannot have one.
  CONSTRAINT memberships_sales_rep_only_in_supplier CHECK (role <> 'sales_rep' OR org_kind = 'supplier'),
  -- Lets rep_assignments point at "user X is a sales_rep of org Y".
  CONSTRAINT memberships_user_org_role_key UNIQUE (user_id, org_id, role)
);
CREATE INDEX memberships_org_idx ON memberships (org_id);

-- rep_assignments: which shops a supplier's sales rep looks after.
CREATE TABLE rep_assignments (
  rep_user_id     uuid NOT NULL,
  supplier_org_id uuid NOT NULL,
  -- Always 'sales_rep'. It exists only so the foreign key below can require
  -- a membership with that exact role.
  rep_role        member_role NOT NULL DEFAULT 'sales_rep' CONSTRAINT rep_assignments_rep_role_is_sales_rep CHECK (rep_role = 'sales_rep'),
  shop_org_id     uuid NOT NULL,
  -- Always 'shop', for the same reason: the foreign key then proves the
  -- assigned organization is a shop.
  shop_kind       org_kind NOT NULL DEFAULT 'shop' CONSTRAINT rep_assignments_shop_kind_is_shop CHECK (shop_kind = 'shop'),
  created_at      timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (rep_user_id, shop_org_id),
  -- The rep must really be a sales_rep of that supplier.
  CONSTRAINT rep_assignments_rep_fkey FOREIGN KEY (rep_user_id, supplier_org_id, rep_role)
    REFERENCES memberships (user_id, org_id, role) ON DELETE CASCADE,
  -- The organization must really be a shop.
  CONSTRAINT rep_assignments_shop_fkey FOREIGN KEY (shop_org_id, shop_kind)
    REFERENCES organizations (id, kind) ON DELETE CASCADE
);
-- The primary key already covers lookups by rep; this one covers "reps of shop X".
CREATE INDEX rep_assignments_shop_idx ON rep_assignments (shop_org_id);

-- supplier_settings: one row of ordering rules per supplier.
CREATE TABLE supplier_settings (
  supplier_org_id    uuid PRIMARY KEY,
  -- Always 'supplier', so the foreign key below proves the org is a supplier.
  supplier_kind      org_kind NOT NULL DEFAULT 'supplier' CONSTRAINT supplier_settings_kind_is_supplier CHECK (supplier_kind = 'supplier'),
  min_order_value    numeric(12,2) NOT NULL DEFAULT 0 CONSTRAINT supplier_settings_min_order_value_not_negative CHECK (min_order_value >= 0),
  -- A supplier must accept at least one way of paying, or nobody can order.
  accepted_methods   payment_method[] NOT NULL DEFAULT '{cash_on_delivery}' CONSTRAINT supplier_settings_accepts_a_method CHECK (cardinality(accepted_methods) >= 1),
  -- How many days a shop has to pay an invoice.
  invoice_terms_days integer CONSTRAINT supplier_settings_invoice_terms_positive CHECK (invoice_terms_days > 0),
  updated_at         timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT supplier_settings_org_fkey FOREIGN KEY (supplier_org_id, supplier_kind)
    REFERENCES organizations (id, kind) ON DELETE CASCADE,
  -- Offering "pay by invoice" without saying when the invoice is due makes no sense.
  CONSTRAINT supplier_settings_invoice_needs_terms
    CHECK (NOT ('invoice' = ANY (accepted_methods)) OR invoice_terms_days IS NOT NULL)
);
