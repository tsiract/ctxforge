package extract

import (
	"strings"
	"testing"
)

func TestExtractTablesFrameworks(t *testing.T) {
	root := t.TempDir()
	write(t, root, "migrations/001_init.sql", "CREATE TABLE users (id INT);\nCREATE TABLE IF NOT EXISTS \"orders\" (id INT);\n")
	write(t, root, "prisma/schema.prisma", "datasource db {\n  provider = \"sqlite\"\n}\n\nmodel Post {\n  id Int\n}\n")
	write(t, root, "app/models.py", "from django.db import models\n\nclass Profile(models.Model):\n    pass\n\nclass Helper:\n    pass\n")
	write(t, root, "db/tables.py", "class Accounts(Base):\n    __tablename__ = \"accounts\"\n")
	write(t, root, "db/migrate/1_create.rb", "create_table :widgets do |t|\nend\n")
	write(t, root, "app/db.php", "Schema::create('invoices', function ($t) {});\n")
	write(t, root, "models/session.js", "module.exports = (sequelize) => sequelize.define('sessions', {});\n")
	write(t, root, "knex/logs.ts", "export async function up(knex) { return knex.schema.createTable('logs', (t) => {}); }\n")
	write(t, root, "entity/article.ts", "@Entity()\nexport class Article {\n}\n")
	write(t, root, "lib/comment.ex", "defmodule Comment do\n  schema \"comments\" do\n  end\nend\n")
	write(t, root, "model/item.go", "package model\n\nfunc (Item) TableName() string { return \"gorm_items\" }\n")
	// A pattern inside a test path must be ignored.
	write(t, root, "migrations/002_test.sql", "CREATE TABLE ignored_test (id INT);\n")

	paths := []string{
		"migrations/001_init.sql", "prisma/schema.prisma", "app/models.py", "db/tables.py",
		"db/migrate/1_create.rb", "app/db.php", "models/session.js", "knex/logs.ts",
		"entity/article.ts", "lib/comment.ex", "model/item.go", "migrations/002_test.sql",
	}
	found := map[string]bool{}
	for _, tb := range extractTables(root, paths) {
		found[tb.Framework+"\x00"+tb.Name] = true
	}

	for _, want := range []struct{ framework, name string }{
		{"sql-ddl", "users"},
		{"sql-ddl", "orders"},
		{"prisma", "Post"},
		{"django-orm", "Profile"},
		{"sqlalchemy", "accounts"},
		{"rails-ar", "widgets"},
		{"laravel", "invoices"},
		{"sequelize", "sessions"},
		{"knex", "logs"},
		{"typeorm", "Article"},
		{"ecto", "comments"},
		{"gorm", "gorm_items"},
	} {
		if !found[want.framework+"\x00"+want.name] {
			t.Errorf("missing table %q (%s)", want.name, want.framework)
		}
	}
	if found["sql-ddl\x00ignored_test"] {
		t.Errorf("test-path table must be ignored")
	}
	if found["django-orm\x00Helper"] {
		t.Errorf("a non-model class must not be reported as a table")
	}
}

func TestExtractTablesDedupAndOrdering(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.sql", "CREATE TABLE users (id INT);\nCREATE TABLE users (id INT);\nCREATE TABLE orders (id INT);\n")

	tables := extractTables(root, []string{"a.sql"})
	if len(tables) != 2 {
		t.Fatalf("expected two deduped tables, got %+v", tables)
	}
	if tables[0].Name != "users" || tables[0].Line != 1 {
		t.Errorf("expected users at line 1 first, got %+v", tables[0])
	}
	if tables[1].Name != "orders" || tables[1].Line != 3 {
		t.Errorf("expected orders at line 3 second, got %+v", tables[1])
	}
}

func TestExtractTablesSkipsOversized(t *testing.T) {
	root := t.TempDir()
	big := strings.Repeat("CREATE TABLE t (id INT);\n", (maxSchemaBytes/20)+10)
	write(t, root, "big.sql", big)
	if got := extractTables(root, []string{"big.sql"}); len(got) != 0 {
		t.Errorf("oversized source file should be skipped, got %+v", got)
	}
}

func TestExtractTablesWiredIntoFacts(t *testing.T) {
	root := t.TempDir()
	write(t, root, "schema.sql", "CREATE TABLE users (id INT);\n")

	f, err := Extract(root, Options{})
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	if len(f.Tables) != 1 || f.Tables[0].Name != "users" {
		t.Fatalf("expected the declared table in facts, got %+v", f.Tables)
	}
	if summary := Summary(f); !strings.Contains(summary, "tables: 1") {
		t.Errorf("summary should count tables:\n%s", summary)
	}
	if summary := Summary(f); !strings.Contains(summary, "declared schema: 1 columns, 0 constraints") {
		t.Errorf("summary should count declared columns:\n%s", summary)
	}
	diff := RenderDiff(Compare(Facts{Tables: []Table{}}, f))
	if !strings.Contains(diff, "tables:") || !strings.Contains(diff, "users") {
		t.Errorf("diff should report the added table:\n%s", diff)
	}
}

func TestExtractTablesReadsDDLColumnsAndConstraints(t *testing.T) {
	root := t.TempDir()
	write(t, root, "migrations/001_init.sql", "CREATE TABLE users (\n"+
		"  id INTEGER PRIMARY KEY,\n"+
		"  email VARCHAR(255) NOT NULL UNIQUE,\n"+
		"  org_id INT REFERENCES orgs(id),\n"+
		"  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,\n"+
		"  CONSTRAINT fk_org FOREIGN KEY (org_id) REFERENCES orgs (id),\n"+
		"  UNIQUE (email, org_id),\n"+
		"  CHECK (id > 0)\n"+
		");\n")

	tables := extractTables(root, []string{"migrations/001_init.sql"})
	if len(tables) != 1 {
		t.Fatalf("expected one table, got %+v", tables)
	}
	tbl := tables[0]
	if tbl.Name != "users" {
		t.Fatalf("expected users, got %q", tbl.Name)
	}
	cols := map[string]Column{}
	for _, c := range tbl.Columns {
		cols[c.Name] = c
	}
	if col := cols["id"]; col.Type != "INTEGER" || !col.PrimaryKey {
		t.Errorf("id: want INTEGER primary key, got %+v", col)
	}
	if col := cols["email"]; col.Type != "VARCHAR(255)" || !col.NotNull || !col.Unique {
		t.Errorf("email: want VARCHAR(255) not null unique, got %+v", col)
	}
	if col := cols["org_id"]; col.Type != "INT" || col.References != "orgs(id)" {
		t.Errorf("org_id: want INT references orgs(id), got %+v", col)
	}
	if col := cols["created_at"]; col.Default != "CURRENT_TIMESTAMP" {
		t.Errorf("created_at: want default CURRENT_TIMESTAMP, got %+v", col)
	}

	byKind := map[string]Constraint{}
	for _, c := range tbl.Constraints {
		byKind[c.Kind] = c
	}
	if fk := byKind["foreign_key"]; fk.Refers != "orgs(id)" || len(fk.Columns) != 1 || fk.Columns[0] != "org_id" {
		t.Errorf("foreign key: got %+v", fk)
	}
	if uq := byKind["unique"]; len(uq.Columns) != 2 || uq.Columns[0] != "email" || uq.Columns[1] != "org_id" {
		t.Errorf("unique: got %+v", uq)
	}
	if ck := byKind["check"]; ck.Check != "id > 0" {
		t.Errorf("check: got %+v", ck)
	}
}

func TestExtractTablesReadsDDLThroughCommentsAndDefaults(t *testing.T) {
	root := t.TempDir()
	write(t, root, "schema.sql", "CREATE TABLE t (\n"+
		"  -- a comment, with a comma\n"+
		"  a INT, /* an inline, comment */\n"+
		"  b TEXT DEFAULT 'x, y'\n"+
		");\n")

	tables := extractTables(root, []string{"schema.sql"})
	if len(tables) != 1 {
		t.Fatalf("expected one table, got %+v", tables)
	}
	if got := len(tables[0].Columns); got != 2 {
		t.Fatalf("expected two columns, got %d: %+v", got, tables[0].Columns)
	}
	if c := tables[0].Columns[1]; c.Name != "b" || c.Default != "'x, y'" {
		t.Errorf("quoted default with a comma should survive: %+v", c)
	}
}

func TestExtractTablesReadsPrismaColumnsAndBlocks(t *testing.T) {
	root := t.TempDir()
	write(t, root, "prisma/schema.prisma", "model Post {\n"+
		"  id        Int      @id @default(autoincrement())\n"+
		"  title     String   @unique\n"+
		"  authorId  Int\n"+
		"  createdAt DateTime @default(now())\n"+
		"  @@index([authorId])\n"+
		"  @@unique([title, authorId])\n"+
		"}\n")

	tables := extractTables(root, []string{"prisma/schema.prisma"})
	if len(tables) != 1 {
		t.Fatalf("expected one model, got %+v", tables)
	}
	tbl := tables[0]
	cols := map[string]Column{}
	for _, c := range tbl.Columns {
		cols[c.Name] = c
	}
	if col := cols["id"]; col.Type != "Int" || !col.PrimaryKey || col.Default != "autoincrement()" {
		t.Errorf("id: want Int primary key default autoincrement(), got %+v", col)
	}
	if col := cols["title"]; col.Type != "String" || !col.Unique {
		t.Errorf("title: want String unique, got %+v", col)
	}
	if col := cols["createdAt"]; col.Default != "now()" {
		t.Errorf("createdAt: want default now(), got %+v", col)
	}
	byKind := map[string]Constraint{}
	for _, c := range tbl.Constraints {
		byKind[c.Kind] = c
	}
	if idx := byKind["index"]; len(idx.Columns) != 1 || idx.Columns[0] != "authorId" {
		t.Errorf("index: got %+v", idx)
	}
	if uq := byKind["unique"]; len(uq.Columns) != 2 || uq.Columns[0] != "title" || uq.Columns[1] != "authorId" {
		t.Errorf("unique: got %+v", uq)
	}
}
