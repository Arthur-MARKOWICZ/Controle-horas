// Package ids generates identifiers like crypto.randomUUID() in the TS backend.
package ids

import (
	"crypto/rand"
	"fmt"
	"regexp"
)

// New returns a random lowercase UUID v4.
func New() string {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		panic(err)
	}
	bytes[6] = (bytes[6] & 0x0f) | 0x40
	bytes[8] = (bytes[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", bytes[0:4], bytes[4:6], bytes[6:8], bytes[8:10], bytes[10:16])
}

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// Valid reports whether value has the canonical UUID shape (any version), the check to run
// before sending a path parameter to a UUID column.
func Valid(value string) bool { return uuidPattern.MatchString(value) }
