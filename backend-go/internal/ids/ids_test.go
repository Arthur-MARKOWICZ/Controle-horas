package ids

import (
	"regexp"
	"testing"
)

var uuidV4 = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestNewGeneratesDistinctLowercaseUUIDv4(t *testing.T) {
	seen := map[string]bool{}
	for range 1000 {
		id := New()
		if !uuidV4.MatchString(id) || seen[id] {
			t.Fatalf("bad or duplicated id %q", id)
		}
		seen[id] = true
	}
}

func TestValid(t *testing.T) {
	cases := map[string]bool{
		"00000000-0000-4000-8000-000000000001": true,
		"A0EEBC99-9C0B-4EF8-BB6D-6BB9BD380A11": true,
		"a0eebc99-9c0b-1ef8-bb6d-6bb9bd380a11": true,
		"a0eebc999c0b4ef8bb6d6bb9bd380a11":     false,
		"not-a-uuid":                           false,
		"":                                     false,
	}
	for value, want := range cases {
		if Valid(value) != want {
			t.Errorf("Valid(%q) = %v", value, !want)
		}
	}
}
