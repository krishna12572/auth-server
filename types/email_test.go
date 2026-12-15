package types

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestEmailValidateAccepts(t *testing.T) {
	for _, s := range []string{
		"alice@example.com",
		"first.last@example.co.jp",
		"user+tag@sub.example.org",
		"a_b-c@my-domain.com",
		strings.Repeat("a", 64) + "@example.com", // longest allowed local part
	} {
		if err := Email(s).Validate(); err != nil {
			t.Errorf("%q rejected: %v", s, err)
		}
	}
}

func TestEmailValidateRejects(t *testing.T) {
	for _, s := range []string{
		"",
		"plainaddress",
		"@example.com",
		"alice@",
		"alice@example",             // no dot in domain
		"user..name@example.com",    // consecutive dots
		".alice@example.com",        // leading dot
		"alice.@example.com",        // trailing dot
		"alice@-example.com",        // label starts with hyphen
		"alice@example-.com",        // label ends with hyphen
		"alice@exa_mple.com",        // invalid character
		"alice@example.c0m",         // numeric top-level domain
		"Alice <alice@example.com>", // display name
		`"alice bob"@example.com`,   // quoted local part
		"alice@[192.168.0.1]",       // IP literal
		" alice@example.com",        // surrounding space
		strings.Repeat("a", 65) + "@example.com",
		"a@" + strings.Repeat("b", 250) + ".com",
	} {
		if err := Email(s).Validate(); err == nil {
			t.Errorf("%q accepted", s)
		}
	}
}

func TestEmailJSONValidates(t *testing.T) {
	var ok struct{ E Email }
	if err := json.Unmarshal([]byte(`{"E":"alice@example.com"}`), &ok); err != nil || ok.E != "alice@example.com" {
		t.Fatalf("valid JSON email: %q, %v", ok.E, err)
	}
	var bad struct{ E Email }
	if err := json.Unmarshal([]byte(`{"E":"not-an-email"}`), &bad); err == nil {
		t.Fatal("invalid JSON email accepted")
	}
}

func TestEmailGraphQLScalar(t *testing.T) {
	var e Email
	if err := e.UnmarshalGQL("alice@example.com"); err != nil || e != "alice@example.com" {
		t.Fatalf("UnmarshalGQL valid: %q, %v", e, err)
	}
	if err := e.UnmarshalGQL("bad"); err == nil {
		t.Fatal("UnmarshalGQL accepted an invalid address")
	}
	if err := e.UnmarshalGQL(42); err == nil {
		t.Fatal("UnmarshalGQL accepted a number")
	}
	var b strings.Builder
	Email("alice@example.com").MarshalGQL(&b)
	if b.String() != `"alice@example.com"` {
		t.Fatalf("MarshalGQL = %s", b.String())
	}
}
