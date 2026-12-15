package database

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestEmbeddedMigrationsAreV1ToV20InOrder(t *testing.T) {
	migrations, err := EmbeddedMigrations()
	if err != nil {
		t.Fatal(err)
	}
	if len(migrations) != 20 {
		t.Fatalf("got %d migrations", len(migrations))
	}
	for index, migration := range migrations {
		if migration.Version != index+1 {
			t.Fatalf("migration %d has version %d", index, migration.Version)
		}
	}
	first, last := migrations[0], migrations[19]
	if first.Description != "create users table" || first.Filename != "V1__create_users_table.sql" {
		t.Fatalf("unexpected first migration %+v", first)
	}
	// sha256sum of the TS files: the same checksum the TS runner stores.
	if first.Checksum != "867042e6222db642be0c249061befffba8fe2017910f0a374016a698354cd0a2" {
		t.Fatalf("V1 checksum = %s", first.Checksum)
	}
	if last.Checksum != "2053187ee78dacf805c924cbbd7f3f8fa7adc23f7bf36925f1c7bf0f256418bb" || last.Description != "add hour justifications" {
		t.Fatalf("unexpected last migration %+v", last)
	}
}

func TestLoadMigrationsNormalizesLineEndingsAndIgnoresOtherFiles(t *testing.T) {
	fsys := fstest.MapFS{
		"V10__ten.sql":       {Data: []byte("SELECT 10;\r\n")},
		"V2__two_words.sql":  {Data: []byte("SELECT 2;\n")},
		"README.md":          {Data: []byte("ignored")},
		"V3_missing_sep.sql": {Data: []byte("ignored")},
		"v4__lowercase.sql":  {Data: []byte("ignored")},
	}
	migrations, err := LoadMigrations(fsys)
	if err != nil {
		t.Fatal(err)
	}
	if len(migrations) != 2 || migrations[0].Version != 2 || migrations[1].Version != 10 {
		t.Fatalf("got %+v", migrations)
	}
	if migrations[0].Description != "two words" {
		t.Fatalf("description = %q", migrations[0].Description)
	}
	unix, _ := LoadMigrations(fstest.MapFS{"V10__ten.sql": {Data: []byte("SELECT 10;\n")}})
	if migrations[1].Checksum != unix[0].Checksum || !strings.Contains(migrations[1].SQL, "\r\n") {
		t.Fatal("CRLF must not change the checksum but SQL must stay untouched")
	}
}

func TestParseIntPrefix(t *testing.T) {
	for raw, want := range map[string]int{"1": 1, "1.1": 1, "11": 11} {
		if got, ok := parseIntPrefix(raw); !ok || got != want {
			t.Errorf("parseIntPrefix(%q) = %d,%v", raw, got, ok)
		}
	}
	if _, ok := parseIntPrefix("baseline"); ok {
		t.Fatal("non-numeric must not parse")
	}
}
