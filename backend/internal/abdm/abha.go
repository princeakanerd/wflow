// Package abdm holds the parts of the Ayushman Bharat Digital Mission (ABDM)
// integration that need no gateway: validating a mother's ABHA identifiers
// and the FHIR identifier system ABDM uses for them [BFR-ABD].
//
// Format checks only. Whether an ABHA exists and belongs to this mother is
// verified by the ABDM gateway (milestone M1), which requires facility
// registration with the National Health Authority; see
// docs/ABDM_INTEGRATION.md. Until then a linked ABHA is "self-declared".
package abdm

import (
	"errors"
	"strings"
	"unicode"
)

// NumberSystem is the FHIR Identifier.system for an ABHA number, as used in
// the NRCeS FHIR Implementation Guide for ABDM.
const NumberSystem = "https://healthid.ndhm.gov.in"

// Address suffixes: production (@abdm) and the ABDM sandbox (@sbx).
var addressDomains = []string{"abdm", "sbx"}

var (
	ErrNumber  = errors.New("an ABHA number has 14 digits, written 12-3456-7890-1234 or without hyphens")
	ErrAddress = errors.New("an ABHA address is 8-18 letters or digits with at most one dot and one underscore, not at either end, followed by @abdm or @sbx")
)

// NormalizeNumber accepts 14 digits with optional spaces or hyphens and
// returns the display form 12-3456-7890-1234.
func NormalizeNumber(s string) (string, error) {
	var digits []rune
	for _, r := range strings.TrimSpace(s) {
		switch {
		case r >= '0' && r <= '9':
			digits = append(digits, r)
		case r == '-' || r == ' ':
		default:
			return "", ErrNumber
		}
	}
	if len(digits) != 14 {
		return "", ErrNumber
	}
	d := string(digits)
	return d[:2] + "-" + d[2:6] + "-" + d[6:10] + "-" + d[10:], nil
}

// NormalizeAddress lower-cases and validates an ABHA address (name@abdm).
func NormalizeAddress(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	name, domain, ok := strings.Cut(s, "@")
	if !ok || !validDomain(domain) || len(name) < 8 || len(name) > 18 {
		return "", ErrAddress
	}
	dots, underscores := 0, 0
	for i, r := range name {
		switch {
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)):
		case r == '.' || r == '_':
			if i == 0 || i == len(name)-1 {
				return "", ErrAddress
			}
			if r == '.' {
				dots++
			} else {
				underscores++
			}
		default:
			return "", ErrAddress
		}
	}
	if dots > 1 || underscores > 1 {
		return "", ErrAddress
	}
	return name + "@" + domain, nil
}

func validDomain(d string) bool {
	for _, want := range addressDomains {
		if d == want {
			return true
		}
	}
	return false
}

// MaskNumber keeps the last four digits, for audit rows and logs.
func MaskNumber(number string) string {
	if len(number) < 4 {
		return "••••"
	}
	return "••-••••-••••-" + number[len(number)-4:]
}
