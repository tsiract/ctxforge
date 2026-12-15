package inventory

import (
	"strings"
	"testing"
)

// TestLoadMissingIsEmpty: reading an inventory that was never written is not an
// error; it returns an empty file stamped with the host and schema.
func TestLoadMissingIsEmpty(t *testing.T) {
	f, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if f.Host != Host || f.Schema != SchemaVersion {
		t.Fatalf("host/schema = %q/%d, want %q/%d", f.Host, f.Schema, Host, SchemaVersion)
	}
	if f.Entries == nil || len(f.Entries) != 0 {
		t.Fatalf("a missing inventory should have a non-nil empty list, got %#v", f.Entries)
	}
}

// TestUpsertDerivesIDAndStampsTime: a blank id is derived from the service and
// the entry is stamped with an UpdatedAt.
func TestUpsertDerivesIDAndStampsTime(t *testing.T) {
	root := t.TempDir()
	f, err := Upsert(root, Entry{Service: "AWS SES"})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
	if len(f.Entries) != 1 {
		t.Fatalf("want one entry, got %+v", f.Entries)
	}
	e := f.Entries[0]
	if e.ID != "aws-ses" {
		t.Fatalf("id = %q, want aws-ses", e.ID)
	}
	if e.UpdatedAt == "" {
		t.Fatal("UpdatedAt should be stamped")
	}
}

// TestUpsertEditsInPlace: an existing entry is replaced where it sits rather
// than moved to the end.
func TestUpsertEditsInPlace(t *testing.T) {
	root := t.TempDir()
	if _, err := Upsert(root, Entry{Service: "Mailgun"}); err != nil {
		t.Fatalf("add mailgun: %v", err)
	}
	if _, err := Upsert(root, Entry{Service: "Stripe"}); err != nil {
		t.Fatalf("add stripe: %v", err)
	}
	f, err := Upsert(root, Entry{ID: "mailgun", Service: "Mailgun", Replacement: "AWS SES"})
	if err != nil {
		t.Fatalf("edit mailgun: %v", err)
	}
	if len(f.Entries) != 2 {
		t.Fatalf("edit should not add a row: %+v", f.Entries)
	}
	if f.Entries[0].ID != "mailgun" || f.Entries[0].Replacement != "AWS SES" {
		t.Fatalf("entry not edited in place: %+v", f.Entries)
	}
	if f.Entries[1].ID != "stripe" {
		t.Fatalf("the other entry should be untouched: %+v", f.Entries)
	}
}

// TestUpsertBlankServiceErrors: a service name is required.
func TestUpsertBlankServiceErrors(t *testing.T) {
	if _, err := Upsert(t.TempDir(), Entry{Service: "   "}); err == nil || !strings.Contains(err.Error(), "service name is required") {
		t.Fatalf("blank service should error, got %v", err)
	}
}

// TestRemoveDeletesAndMissingErrors: removing an entry drops it; removing it
// again reports it is gone.
func TestRemoveDeletesAndMissingErrors(t *testing.T) {
	root := t.TempDir()
	if _, err := Upsert(root, Entry{Service: "Mailgun"}); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	f, err := Remove(root, "mailgun")
	if err != nil {
		t.Fatalf("remove: %v", err)
	}
	if len(f.Entries) != 0 {
		t.Fatalf("remove left entries: %+v", f.Entries)
	}
	if _, err := Remove(root, "mailgun"); err == nil || !strings.Contains(err.Error(), "no inventory entry") {
		t.Fatalf("removing again should error, got %v", err)
	}
}

// TestSaveLoadRoundTrip: what is saved is what is loaded.
func TestSaveLoadRoundTrip(t *testing.T) {
	root := t.TempDir()
	if _, err := Upsert(root, Entry{Service: "Mailgun", Note: "sending", Replacement: "AWS SES"}); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	f, err := Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if f.Host != Host || f.Schema != SchemaVersion {
		t.Fatalf("host/schema not forced on save: %q/%d", f.Host, f.Schema)
	}
	if len(f.Entries) != 1 || f.Entries[0].Note != "sending" || f.Entries[0].Replacement != "AWS SES" {
		t.Fatalf("round-trip mismatch: %+v", f.Entries)
	}
}

// TestSlug covers the id derivation.
func TestSlug(t *testing.T) {
	cases := map[string]string{
		"AWS SES":            "aws-ses",
		"Sendgrid_Email":     "sendgrid-email",
		"  Twilio  ":         "twilio",
		"already--dashed":    "already-dashed",
		"!!!":                "service",
		"":                   "service",
		"A/B Testing Co (X)": "ab-testing-co-x",
	}
	for in, want := range cases {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}
