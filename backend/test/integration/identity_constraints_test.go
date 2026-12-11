// Package integration holds tests that need a real Postgres database.
//
// These tests prove that the rules in migration 000002_identity are enforced by
// the database itself. Each test tries to save bad data and checks that Postgres
// refuses it with the expected error code AND the expected rule (constraint)
// name. If someone deletes a rule from the migration, its test fails.
//
// They skip when TEST_DATABASE_URL is not set, like the migrator tests.
package integration

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" database/sql driver

	"github.com/ahmed3560/Graduation-Project/backend/internal/migrator"
	"github.com/ahmed3560/Graduation-Project/backend/migrations"
)

// Postgres error codes (SQLSTATE) we expect.
const (
	uniqueViolation     = "23505"
	checkViolation      = "23514"
	foreignKeyViolation = "23503"
	invalidTextValue    = "22P02" // e.g. a value that is not in an enum
)

// env is one test's private database: its own schema with every real
// migration applied.
type env struct {
	db     *sql.DB
	m      *migrator.Migrator
	schema string
}

func setup(t *testing.T) *env {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping database tests")
	}

	// citext must live in public so every test schema can use it. If it were
	// created inside one test schema, dropping that schema would remove it.
	admin, err := sql.Open("pgx", base)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close() })
	if _, err := admin.Exec("CREATE EXTENSION IF NOT EXISTS citext SCHEMA public"); err != nil {
		t.Fatalf("create citext: %v", err)
	}

	suffix := make([]byte, 6)
	if _, err := rand.Read(suffix); err != nil {
		t.Fatal(err)
	}
	schema := "identity_test_" + hex.EncodeToString(suffix)
	if _, err := admin.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	t.Cleanup(func() { _, _ = admin.Exec("DROP SCHEMA " + schema + " CASCADE") })

	// New tables and types go into the test schema; "public" stays on the
	// path so the citext type can still be found.
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema+",public")
	u.RawQuery = q.Encode()

	m, err := migrator.New(u.String(), migrations.FS)
	if err != nil {
		t.Fatalf("migrator.New: %v", err)
	}
	t.Cleanup(func() { _ = m.Close() })
	if err := m.Up(); err != nil {
		t.Fatalf("migrate up: %v", err)
	}

	db, err := sql.Open("pgx", u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return &env{db: db, m: m, schema: schema}
}

// expectRejected fails the test unless err is a Postgres error with this code.
// When constraint is not empty, the error must also name that rule.
func expectRejected(t *testing.T, err error, code, constraint string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected Postgres error %s (%s), but the insert was accepted", code, constraint)
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("expected a Postgres error, got %T: %v", err, err)
	}
	if pgErr.Code != code {
		t.Fatalf("error code = %s, want %s (%v)", pgErr.Code, code, err)
	}
	if constraint != "" && pgErr.ConstraintName != constraint {
		t.Fatalf("rule = %q, want %q (%v)", pgErr.ConstraintName, constraint, err)
	}
}

func mustExec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

// --- helpers that insert valid rows and return their id ---

func addUser(t *testing.T, db *sql.DB, email string) string {
	t.Helper()
	var id string
	err := db.QueryRow(`
		INSERT INTO users (id, email, password_hash, first_name, last_name, phone)
		VALUES (gen_random_uuid(), $1, 'hash', 'Ali', 'Hassan', '0100000000')
		RETURNING id`, email).Scan(&id)
	if err != nil {
		t.Fatalf("add user %s: %v", email, err)
	}
	return id
}

func addOrg(t *testing.T, db *sql.DB, kind, createdBy string) string {
	t.Helper()
	var id string
	err := db.QueryRow(`
		INSERT INTO organizations (id, kind, name, phone, city, area, address, created_by)
		VALUES (gen_random_uuid(), $1, 'Org', '0100000000', 'Cairo', 'Nasr City', '1 Street', $2)
		RETURNING id`, kind, createdBy).Scan(&id)
	if err != nil {
		t.Fatalf("add %s org: %v", kind, err)
	}
	return id
}

func addMember(t *testing.T, db *sql.DB, userID, orgID, kind, role string) {
	t.Helper()
	mustExec(t, db, `INSERT INTO memberships (user_id, org_id, org_kind, role) VALUES ($1, $2, $3, $4)`,
		userID, orgID, kind, role)
}

// --- the cases from the handoff ---

// 1. Emails are unique even when only the capitals differ (citext + UNIQUE).
func TestEmailUniqueIgnoringCase(t *testing.T) {
	e := setup(t)
	addUser(t, e.db, "ali@example.com")

	_, err := e.db.Exec(`
		INSERT INTO users (id, email, password_hash, first_name, last_name, phone)
		VALUES (gen_random_uuid(), 'ALI@Example.COM', 'hash', 'Ali', 'Hassan', '0100000000')`)
	expectRejected(t, err, uniqueViolation, "users_email_key")
}

// 2. Names made only of spaces are refused.
func TestBlankNamesRejected(t *testing.T) {
	e := setup(t)

	_, err := e.db.Exec(`
		INSERT INTO users (id, email, password_hash, first_name, last_name, phone)
		VALUES (gen_random_uuid(), 'a@example.com', 'hash', '   ', 'Hassan', '0100000000')`)
	expectRejected(t, err, checkViolation, "users_first_name_not_blank")

	user := addUser(t, e.db, "b@example.com")
	_, err = e.db.Exec(`
		INSERT INTO organizations (id, kind, name, phone, city, area, address, created_by)
		VALUES (gen_random_uuid(), 'shop', '  ', '0100000000', 'Cairo', 'Nasr City', '1 Street', $1)`, user)
	expectRejected(t, err, checkViolation, "organizations_name_not_blank")
}

// 3. A shop cannot have a sales rep.
func TestSalesRepInShopRejected(t *testing.T) {
	e := setup(t)
	user := addUser(t, e.db, "rep@example.com")
	shop := addOrg(t, e.db, "shop", user)

	_, err := e.db.Exec(`INSERT INTO memberships (user_id, org_id, org_kind, role) VALUES ($1, $2, 'shop', 'sales_rep')`,
		user, shop)
	expectRejected(t, err, checkViolation, "memberships_sales_rep_only_in_supplier")
}

// 4. A membership cannot lie about the organization's kind. Without this, the
// rule in test 3 could be dodged by calling a shop a "supplier".
func TestMembershipKindMustMatchOrg(t *testing.T) {
	e := setup(t)
	user := addUser(t, e.db, "x@example.com")
	shop := addOrg(t, e.db, "shop", user)

	_, err := e.db.Exec(`INSERT INTO memberships (user_id, org_id, org_kind, role) VALUES ($1, $2, 'supplier', 'sales_rep')`,
		user, shop)
	expectRejected(t, err, foreignKeyViolation, "memberships_org_fkey")
}

// 5. A rep can only be assigned to a shop, and only if they really are a
// sales_rep of that supplier.
func TestRepAssignmentRules(t *testing.T) {
	e := setup(t)
	owner := addUser(t, e.db, "owner@example.com")
	supplier := addOrg(t, e.db, "supplier", owner)
	otherSupplier := addOrg(t, e.db, "supplier", owner)
	shop := addOrg(t, e.db, "shop", owner)

	rep := addUser(t, e.db, "rep@example.com")
	addMember(t, e.db, rep, supplier, "supplier", "sales_rep")
	staff := addUser(t, e.db, "staff@example.com")
	addMember(t, e.db, staff, supplier, "supplier", "staff")

	t.Run("assigned to a supplier instead of a shop", func(t *testing.T) {
		_, err := e.db.Exec(`INSERT INTO rep_assignments (rep_user_id, supplier_org_id, shop_org_id) VALUES ($1, $2, $3)`,
			rep, supplier, otherSupplier)
		expectRejected(t, err, foreignKeyViolation, "rep_assignments_shop_fkey")
	})
	t.Run("user is staff, not a sales_rep", func(t *testing.T) {
		_, err := e.db.Exec(`INSERT INTO rep_assignments (rep_user_id, supplier_org_id, shop_org_id) VALUES ($1, $2, $3)`,
			staff, supplier, shop)
		expectRejected(t, err, foreignKeyViolation, "rep_assignments_rep_fkey")
	})
	t.Run("user is a rep, but of a different supplier", func(t *testing.T) {
		_, err := e.db.Exec(`INSERT INTO rep_assignments (rep_user_id, supplier_org_id, shop_org_id) VALUES ($1, $2, $3)`,
			rep, otherSupplier, shop)
		expectRejected(t, err, foreignKeyViolation, "rep_assignments_rep_fkey")
	})
	t.Run("trying to set the helper column to another role", func(t *testing.T) {
		_, err := e.db.Exec(`INSERT INTO rep_assignments (rep_user_id, supplier_org_id, rep_role, shop_org_id) VALUES ($1, $2, 'staff', $3)`,
			staff, supplier, shop)
		expectRejected(t, err, checkViolation, "rep_assignments_rep_role_is_sales_rep")
	})
}

// 6. Only suppliers have supplier settings.
func TestSupplierSettingsForShopRejected(t *testing.T) {
	e := setup(t)
	user := addUser(t, e.db, "x@example.com")
	shop := addOrg(t, e.db, "shop", user)

	_, err := e.db.Exec(`INSERT INTO supplier_settings (supplier_org_id) VALUES ($1)`, shop)
	expectRejected(t, err, foreignKeyViolation, "supplier_settings_org_fkey")
}

// 7. Accepting invoices needs payment terms.
func TestInvoiceNeedsTerms(t *testing.T) {
	e := setup(t)
	user := addUser(t, e.db, "x@example.com")
	supplier := addOrg(t, e.db, "supplier", user)

	_, err := e.db.Exec(`INSERT INTO supplier_settings (supplier_org_id, accepted_methods) VALUES ($1, '{cash_on_delivery,invoice}')`,
		supplier)
	expectRejected(t, err, checkViolation, "supplier_settings_invoice_needs_terms")

	mustExec(t, e.db, `INSERT INTO supplier_settings (supplier_org_id, accepted_methods, invoice_terms_days) VALUES ($1, '{cash_on_delivery,invoice}', 30)`,
		supplier)
}

// 8. Enum columns refuse values outside their list.
func TestInvalidEnumValueRejected(t *testing.T) {
	e := setup(t)

	_, err := e.db.Exec(`
		INSERT INTO users (id, email, password_hash, first_name, last_name, phone, status)
		VALUES (gen_random_uuid(), 'x@example.com', 'hash', 'Ali', 'Hassan', '0100000000', $1)`, "deleted")
	expectRejected(t, err, invalidTextValue, "")
}

// 9. A complete, valid setup is accepted. This guards against rules that are
// so strict they block normal use.
func TestValidDataAccepted(t *testing.T) {
	e := setup(t)
	owner := addUser(t, e.db, "owner@example.com")
	supplier := addOrg(t, e.db, "supplier", owner)
	shop := addOrg(t, e.db, "shop", owner)
	addMember(t, e.db, owner, supplier, "supplier", "owner")

	rep := addUser(t, e.db, "rep@example.com")
	addMember(t, e.db, rep, supplier, "supplier", "sales_rep")

	mustExec(t, e.db, `INSERT INTO rep_assignments (rep_user_id, supplier_org_id, shop_org_id) VALUES ($1, $2, $3)`,
		rep, supplier, shop)
	mustExec(t, e.db, `INSERT INTO supplier_settings (supplier_org_id, min_order_value, accepted_methods, invoice_terms_days)
		VALUES ($1, 500, '{cash_on_delivery,invoice}', 30)`, supplier)

	var n int
	if err := e.db.QueryRow(`SELECT count(*) FROM rep_assignments`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("rep_assignments rows = %d, err = %v; want 1", n, err)
	}
}

// 10. down 1 removes every table and type of 000002; up brings them back.
func TestDownOneAndUpAgain(t *testing.T) {
	e := setup(t)
	tables := []string{"users", "organizations", "memberships", "rep_assignments", "supplier_settings"}
	types := []string{"user_status", "org_kind", "org_status", "member_role", "payment_method"}

	count := func(query string, names []string) int {
		t.Helper()
		n := 0
		for _, name := range names {
			var exists bool
			if err := e.db.QueryRow(query, e.schema, name).Scan(&exists); err != nil {
				t.Fatal(err)
			}
			if exists {
				n++
			}
		}
		return n
	}
	tableQ := `SELECT EXISTS (SELECT 1 FROM pg_tables WHERE schemaname = $1 AND tablename = $2)`
	typeQ := `SELECT EXISTS (SELECT 1 FROM pg_type t JOIN pg_namespace n ON n.oid = t.typnamespace WHERE n.nspname = $1 AND t.typname = $2)`
	version := func() uint {
		t.Helper()
		v, dirty, err := e.m.Version()
		if err != nil || dirty {
			t.Fatalf("version: v=%d dirty=%v err=%v", v, dirty, err)
		}
		return v
	}

	if v := version(); v != 2 {
		t.Fatalf("version after up = %d, want 2", v)
	}

	if err := e.m.Down(1); err != nil {
		t.Fatalf("down 1: %v", err)
	}
	if v := version(); v != 1 {
		t.Errorf("version after down 1 = %d, want 1", v)
	}
	if n := count(tableQ, tables); n != 0 {
		t.Errorf("%d identity tables left after down 1, want 0", n)
	}
	if n := count(typeQ, types); n != 0 {
		t.Errorf("%d identity types left after down 1, want 0", n)
	}

	if err := e.m.Up(); err != nil {
		t.Fatalf("up again: %v", err)
	}
	if v := version(); v != 2 {
		t.Errorf("version after up again = %d, want 2", v)
	}
	if n := count(tableQ, tables); n != 5 {
		t.Errorf("%d identity tables after up again, want 5", n)
	}
	if n := count(typeQ, types); n != 5 {
		t.Errorf("%d identity types after up again, want 5", n)
	}
}
