// Package types holds custom Go types used by Ent fields. They live outside
// ent/schema because the generated Ent code imports them, and ent/schema imports
// the privacy rules, which import the generated code (that would be a cycle).
package types

import (
	"fmt"
	"io"
	"net/mail"
	"strconv"
	"strings"
)

// Email is a validated email address. It is used as the Go type of the
// user.email field, as the GraphQL Email scalar, and in JSON.
type Email string

// Validate accepts a plain address like "alice@example.com".
//
// net/mail.ParseAddress does the RFC 5322 parsing (it rejects consecutive,
// leading and trailing dots). It also accepts things a sign-up form should not,
// so the extra checks below reject display names ("Bob <b@x.com>"), quoted local
// parts, IP-literal domains, too-long parts (RFC 5321) and bad domain labels.
func (e Email) Validate() error {
	s := string(e)
	if s == "" {
		return fmt.Errorf("invalid email address: empty")
	}
	if len(s) > 254 {
		return fmt.Errorf("invalid email address: longer than 254 characters")
	}
	addr, err := mail.ParseAddress(s)
	if err != nil || addr.Name != "" || addr.Address != s {
		return fmt.Errorf("invalid email address: %q", s)
	}
	at := strings.LastIndexByte(s, '@')
	local, domain := s[:at], s[at+1:]
	if len(local) > 64 {
		return fmt.Errorf("invalid email address: local part longer than 64 characters")
	}
	if strings.ContainsAny(local, "\"\\ ") {
		return fmt.Errorf("invalid email address: quoted local parts are not allowed")
	}
	return validateDomain(domain)
}

func validateDomain(domain string) error {
	labels := strings.Split(domain, ".")
	if len(labels) < 2 {
		return fmt.Errorf("invalid email domain %q: needs a dot", domain)
	}
	for _, l := range labels {
		if l == "" || len(l) > 63 {
			return fmt.Errorf("invalid email domain %q: empty or too-long label", domain)
		}
		if l[0] == '-' || l[len(l)-1] == '-' {
			return fmt.Errorf("invalid email domain %q: label starts or ends with a hyphen", domain)
		}
		for _, c := range l {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
				return fmt.Errorf("invalid email domain %q: invalid character %q", domain, c)
			}
		}
	}
	tld := labels[len(labels)-1]
	if len(tld) < 2 || strings.Trim(tld, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
		return fmt.Errorf("invalid email domain %q: top-level domain must be letters", domain)
	}
	return nil
}

// UnmarshalText validates, so JSON input is checked too.
func (e *Email) UnmarshalText(text []byte) error {
	v := Email(text)
	if err := v.Validate(); err != nil {
		return err
	}
	*e = v
	return nil
}

// MarshalText returns the address as is.
func (e Email) MarshalText() ([]byte, error) {
	return []byte(e), nil
}

// UnmarshalGQL implements graphql.Unmarshaler: GraphQL input is validated.
func (e *Email) UnmarshalGQL(v any) error {
	s, ok := v.(string)
	if !ok {
		return fmt.Errorf("email must be a string")
	}
	return e.UnmarshalText([]byte(s))
}

// MarshalGQL implements graphql.Marshaler.
func (e Email) MarshalGQL(w io.Writer) {
	_, _ = io.WriteString(w, strconv.Quote(string(e)))
}
