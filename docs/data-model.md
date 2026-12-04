# Data Model and Rules (v0.1)

B2B marketplace: suppliers sell products, shops buy them, sales reps work for a supplier and bring in or order for shops.

Database: PostgreSQL. Backend: Go. Nothing here is code yet except the SQL, and the SQL is the first migration.

## 1. Assumptions (change these and the model changes)

1. A **sales rep works for one supplier**. They are not independent.
2. A **shop places an order with one supplier at a time**. A cart that spans suppliers is split into one order per supplier.
3. A rep **can place an order on behalf of a shop** they are assigned to. The order records both the shop (buyer) and the rep (who placed it).
4. All catalog visibility is public to active shops for now. No per-shop prices or private catalogs.
5. One currency for the whole platform. No payment processing in v0.1 (cash or invoice outside the system).
6. Platform admins are a flag on the user, not a member of any organization.

## 2. Entities and relationships

```
users ──< memberships >── organizations (kind: supplier | shop)
                               │
          supplier ──< products
          supplier ──< orders >── shop (buyer)
                          │
                          ├──< order_items >── products
                          └──< order_status_history

rep_assignments: (rep user in a supplier) ── assigned to ── (shop)
idempotency_keys: one row per client-supplied key, protects order creation from retries
```

- **users**: a person with a login.
- **organizations**: either a supplier or a shop. This is the tenant boundary.
- **memberships**: which user belongs to which organization, with what role (`owner`, `staff`, `sales_rep`).
- **rep_assignments**: which shops a rep is responsible for.
- **products**: belong to exactly one supplier.
- **orders / order_items**: one buyer shop, one supplier, a list of items with a price snapshot.
- **order_status_history**: append-only log of every status change.

## 3. Schema

```sql
CREATE EXTENSION IF NOT EXISTS citext;

CREATE TYPE user_status    AS ENUM ('active', 'disabled');
CREATE TYPE org_kind       AS ENUM ('supplier', 'shop');
CREATE TYPE org_status     AS ENUM ('pending', 'active', 'suspended');
CREATE TYPE member_role    AS ENUM ('owner', 'staff', 'sales_rep');
CREATE TYPE product_status AS ENUM ('draft', 'active', 'archived');
CREATE TYPE order_status   AS ENUM ('placed', 'confirmed', 'rejected', 'shipped', 'delivered', 'cancelled');

-- IDs are UUIDv7, generated in Go (github.com/google/uuid NewV7), not by the database.

CREATE TABLE users (
  id                uuid PRIMARY KEY,
  email             citext NOT NULL UNIQUE,
  password_hash     text NOT NULL,
  full_name         text NOT NULL CHECK (length(btrim(full_name)) > 0),
  is_platform_admin boolean NOT NULL DEFAULT false,
  status            user_status NOT NULL DEFAULT 'active',
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE organizations (
  id         uuid PRIMARY KEY,
  kind       org_kind NOT NULL,
  name       text NOT NULL CHECK (length(btrim(name)) > 0),
  phone      text NOT NULL,
  address    text NOT NULL,
  status     org_status NOT NULL DEFAULT 'pending',
  created_by uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (id, kind)                       -- lets other tables prove "this org is a shop / supplier"
);
CREATE INDEX organizations_created_by_idx ON organizations (created_by);

CREATE TABLE memberships (
  user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  org_id     uuid NOT NULL,
  org_kind   org_kind NOT NULL,
  role       member_role NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, org_id),
  FOREIGN KEY (org_id, org_kind) REFERENCES organizations (id, kind) ON DELETE CASCADE,
  CHECK (role <> 'sales_rep' OR org_kind = 'supplier'),   -- reps only exist inside suppliers
  UNIQUE (user_id, org_id, role)
);
CREATE INDEX memberships_org_idx ON memberships (org_id);

CREATE TABLE rep_assignments (
  rep_user_id     uuid NOT NULL,
  supplier_org_id uuid NOT NULL,
  rep_role        member_role NOT NULL DEFAULT 'sales_rep' CHECK (rep_role = 'sales_rep'),
  shop_org_id     uuid NOT NULL,
  shop_kind       org_kind NOT NULL DEFAULT 'shop' CHECK (shop_kind = 'shop'),
  created_at      timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (rep_user_id, shop_org_id),
  FOREIGN KEY (rep_user_id, supplier_org_id, rep_role)
    REFERENCES memberships (user_id, org_id, role) ON DELETE CASCADE,
  FOREIGN KEY (shop_org_id, shop_kind)
    REFERENCES organizations (id, kind) ON DELETE CASCADE
);
CREATE INDEX rep_assignments_shop_idx ON rep_assignments (shop_org_id);

CREATE TABLE products (
  id              uuid PRIMARY KEY,
  supplier_org_id uuid NOT NULL,
  supplier_kind   org_kind NOT NULL DEFAULT 'supplier' CHECK (supplier_kind = 'supplier'),
  sku             text NOT NULL CHECK (length(btrim(sku)) > 0),
  name            text NOT NULL CHECK (length(btrim(name)) > 0),
  description     text NOT NULL DEFAULT '',
  unit            text NOT NULL,                              -- 'box', 'kg', 'piece'
  price           numeric(12,2) NOT NULL CHECK (price >= 0),
  min_order_qty   integer NOT NULL DEFAULT 1 CHECK (min_order_qty >= 1),
  stock_qty       integer NOT NULL DEFAULT 0 CHECK (stock_qty >= 0),
  status          product_status NOT NULL DEFAULT 'draft',
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (supplier_org_id, supplier_kind) REFERENCES organizations (id, kind) ON DELETE RESTRICT,
  UNIQUE (supplier_org_id, sku),
  UNIQUE (id, supplier_org_id)            -- lets order_items prove the product belongs to the order's supplier
);
CREATE INDEX products_supplier_status_idx ON products (supplier_org_id, status);

CREATE TABLE orders (
  id              uuid PRIMARY KEY,
  order_no        bigint GENERATED ALWAYS AS IDENTITY UNIQUE,  -- human-friendly number, never used as a key in URLs
  buyer_org_id    uuid NOT NULL,
  buyer_kind      org_kind NOT NULL DEFAULT 'shop' CHECK (buyer_kind = 'shop'),
  supplier_org_id uuid NOT NULL,
  supplier_kind   org_kind NOT NULL DEFAULT 'supplier' CHECK (supplier_kind = 'supplier'),
  placed_by       uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
  status          order_status NOT NULL DEFAULT 'placed',
  note            text NOT NULL DEFAULT '',
  version         integer NOT NULL DEFAULT 1,                  -- optimistic locking
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (buyer_org_id, buyer_kind)       REFERENCES organizations (id, kind) ON DELETE RESTRICT,
  FOREIGN KEY (supplier_org_id, supplier_kind) REFERENCES organizations (id, kind) ON DELETE RESTRICT,
  UNIQUE (id, supplier_org_id)
);
CREATE INDEX orders_buyer_idx    ON orders (buyer_org_id, created_at DESC);
CREATE INDEX orders_supplier_idx ON orders (supplier_org_id, status, created_at DESC);
CREATE INDEX orders_placed_by_idx ON orders (placed_by);

CREATE TABLE order_items (
  id              uuid PRIMARY KEY,
  order_id        uuid NOT NULL,
  supplier_org_id uuid NOT NULL,
  product_id      uuid NOT NULL,
  product_name    text NOT NULL,                               -- snapshot at order time
  unit_price      numeric(12,2) NOT NULL CHECK (unit_price >= 0),  -- snapshot at order time
  quantity        integer NOT NULL CHECK (quantity > 0),
  line_total      numeric(12,2) GENERATED ALWAYS AS (unit_price * quantity) STORED,
  FOREIGN KEY (order_id, supplier_org_id)   REFERENCES orders   (id, supplier_org_id) ON DELETE CASCADE,
  FOREIGN KEY (product_id, supplier_org_id) REFERENCES products (id, supplier_org_id) ON DELETE RESTRICT,
  UNIQUE (order_id, product_id)
);
CREATE INDEX order_items_product_idx ON order_items (product_id);

-- The order total is NOT stored. It cannot drift if it is never copied.
CREATE VIEW order_totals AS
  SELECT order_id, sum(line_total) AS total, count(*) AS item_count
  FROM order_items GROUP BY order_id;

-- Legal status moves live in the database as data.
CREATE TABLE order_transitions (
  from_status order_status NOT NULL,
  to_status   order_status NOT NULL,
  PRIMARY KEY (from_status, to_status)
);
INSERT INTO order_transitions VALUES
  ('placed',    'confirmed'),
  ('placed',    'rejected'),
  ('placed',    'cancelled'),
  ('confirmed', 'shipped'),
  ('confirmed', 'cancelled'),
  ('shipped',   'delivered');

CREATE TABLE order_status_history (
  id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  order_id    uuid NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
  from_status order_status,                                    -- NULL only for the creation row
  to_status   order_status NOT NULL,
  changed_by  uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
  changed_at  timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (from_status, to_status) REFERENCES order_transitions (from_status, to_status),
  CHECK ((from_status IS NULL AND to_status = 'placed') OR from_status IS NOT NULL)
);
CREATE INDEX order_status_history_order_idx ON order_status_history (order_id, changed_at);
CREATE INDEX order_status_history_changed_by_idx ON order_status_history (changed_by);

-- Protects "place order" from double submits and client retries.
CREATE TABLE idempotency_keys (
  user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  key          text NOT NULL,
  request_hash text NOT NULL,                                  -- same key + different body = reject
  order_id     uuid REFERENCES orders (id) ON DELETE CASCADE,  -- NULL means "in progress"
  created_at   timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, key)
);
```

## 4. Invariants: what must never be false, and what enforces it

| Rule | Enforced by |
|---|---|
| Emails are unique, case-insensitive | `citext` + `UNIQUE` |
| A sales rep can only belong to a supplier | `CHECK` on `memberships` |
| A rep can only be assigned to a shop, and only if they are a rep in a supplier | composite FKs on `rep_assignments` |
| An order's buyer is a shop and its supplier is a supplier | composite FKs to `organizations (id, kind)` |
| Every item in an order belongs to that order's supplier | composite FKs through `(id, supplier_org_id)` |
| No negative price, stock, or quantity; quantity at least 1 | `CHECK` |
| SKU unique per supplier | `UNIQUE (supplier_org_id, sku)` |
| A product appears once per order | `UNIQUE (order_id, product_id)` |
| An order cannot move to an illegal status | FK from history to `order_transitions` |
| Order total always equals the sum of its lines | not stored, computed in `order_totals` |
| Stock never goes below zero, even under concurrent orders | `CHECK (stock_qty >= 0)` plus atomic update (section 7) |
| Old orders keep their original price and product name | snapshot columns on `order_items`, `ON DELETE RESTRICT` on products |
| Who may trigger a transition | **application layer only** (section 6). The schema cannot express it. |

## 5. Order lifecycle

```
placed ──> confirmed ──> shipped ──> delivered
  │            │
  ├──> rejected│
  └──> cancelled <──────┘
```

- Terminal states: `delivered`, `rejected`, `cancelled`. Nothing leaves them.
- `placed -> confirmed | rejected`: the supplier decides.
- `placed -> cancelled`: the buyer side (shop, or the rep who placed it).
- `confirmed -> cancelled`: the supplier. Stock is returned.
- `confirmed -> shipped -> delivered`: the supplier.
- Every status change is one transaction that does three things together: update `orders.status` and `version`, insert the history row, and restore stock if the new status is `cancelled` or `rejected`.

## 6. Who can do what

| Actor | Products | Orders | Other |
|---|---|---|---|
| **Shop owner/staff** | Read `active` products of `active` suppliers | Create orders for their own shop. Read their shop's orders. Cancel while `placed`. | Manage their org's members |
| **Supplier owner/staff** | Full control of their own products | Read all orders addressed to them. Confirm, reject, ship, deliver, cancel (while `confirmed`). | Manage members and rep assignments |
| **Sales rep** | Read their supplier's products | Create orders on behalf of **assigned shops only**. Read orders of assigned shops with their supplier. Cancel what they placed while `placed`. | Onboard a shop (shop starts as `pending`) |
| **Platform admin** | Read all | Read all | Approve `pending` organizations, suspend users and orgs. Every admin action is logged. |

Rules that apply to everyone:
- A user from a `pending` or `suspended` organization cannot place or confirm orders.
- A disabled user cannot log in, and existing sessions stop working.
- No one ever sees another organization's draft products or another shop's orders.

**How this is enforced.** Use Postgres Row Level Security so a bug in the Go code fails closed instead of leaking data. Each request runs in a transaction that starts with `SET LOCAL app.user_id = '<uuid>'`. Example policy for orders:

```sql
ALTER TABLE orders ENABLE ROW LEVEL SECURITY;
ALTER TABLE orders FORCE ROW LEVEL SECURITY;   -- the app's DB role must NOT be the table owner

CREATE POLICY orders_select ON orders FOR SELECT USING (
     -- shop members see their shop's orders
     buyer_org_id IN (SELECT org_id FROM memberships
                      WHERE user_id = current_setting('app.user_id')::uuid)
     -- supplier owner/staff see everything addressed to their supplier
  OR supplier_org_id IN (SELECT org_id FROM memberships
                         WHERE user_id = current_setting('app.user_id')::uuid
                           AND role IN ('owner', 'staff'))
     -- reps see only their assigned shops
  OR buyer_org_id IN (SELECT shop_org_id FROM rep_assignments
                      WHERE rep_user_id = current_setting('app.user_id')::uuid)
     -- platform admin sees all
  OR EXISTS (SELECT 1 FROM users
             WHERE id = current_setting('app.user_id')::uuid AND is_platform_admin)
);
```

Policies for `products`, `memberships`, and `rep_assignments` follow the same pattern and get written in the auth step. The role-and-transition checks (the last row of the invariants table) stay in Go, and each one needs a test.

## 7. Concurrency and retries

- **Stock.** When an order is placed, each item runs an atomic update: `UPDATE products SET stock_qty = stock_qty - $qty WHERE id = $id AND stock_qty >= $qty AND status = 'active'`. If it updates zero rows, the whole order fails with a stable "insufficient stock" error and nothing is written. No read-then-write.
- **Double submit.** The client sends an `Idempotency-Key` header on "place order". Insert into `idempotency_keys` first. Same key and same body returns the original order. Same key and different body returns 422.
- **Status changes.** `UPDATE orders SET status = $new, version = version + 1 WHERE id = $id AND version = $expected`. Zero rows updated means someone else changed it, so return 409.
- **Pricing.** The price and name are copied into `order_items` in the same transaction that creates the order, so later price edits never change old orders.

## 8. Deleting things

No soft deletes (`deleted_at`) anywhere.

- Products are never deleted once ordered: set `status = 'archived'`. `ON DELETE RESTRICT` guarantees this.
- Users are disabled, not deleted.
- Organizations are suspended, not deleted.
- Order history is permanent.

## 9. Not modelled yet (deliberately)

Refresh tokens and sessions (auth step), carts (client state for now), notifications, product images and categories, search, per-shop pricing, payments, delivery tracking, rep commission.

## 10. Open questions

1. Are reps employees of a supplier (assumption 1), or independent agents who can sell for several suppliers? Independent reps would need a different link table.
2. Can one shop have several reps from the same supplier?
3. How do shops pay (cash on delivery, invoice, online)? This decides whether a `payments` table is needed in v1.
4. Can a supplier require a minimum order value, not just a minimum quantity per product?
