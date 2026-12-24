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
		{"sql-ddl", "users"}, {"sql-ddl", "orders"},
		{"prisma", "Post"}, {"django-orm", "Profile"}, {"sqlalchemy", "accounts"},
		{"rails-ar", "widgets"}, {"laravel", "invoices"}, {"sequelize", "sessions"},
		{"knex", "logs"}, {"typeorm", "Article"}, {"ecto", "comments"}, {"gorm", "gorm_items"},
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
	diff := RenderDiff(Compare(Facts{Tables: []Table{}}, f))
	if !strings.Contains(diff, "tables:") || !strings.Contains(diff, "users") {
		t.Errorf("diff should report the added table:\n%s", diff)
	}
}
