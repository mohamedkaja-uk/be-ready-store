package main

import (
"errors"
"net/mail"
"strings"
)

var ErrInvalidEmail = errors.New("invalid email address")

// NormalizeAndValidateEmail trims whitespace, lowercases the address,
// and ensures it is a bare email address with a dot-qualified domain.
func NormalizeAndValidateEmail(raw string) (string, error) {
cleaned := strings.ToLower(strings.TrimSpace(raw))
if cleaned == "" || len(cleaned) > 254 {
return "", ErrInvalidEmail
}

addr, err := mail.ParseAddress(cleaned)
if err != nil || addr.Address != cleaned {
return "", ErrInvalidEmail
}

atIdx := strings.LastIndexByte(cleaned, '@')
if atIdx <= 0 || atIdx >= len(cleaned)-1 {
return "", ErrInvalidEmail
}

localPart := cleaned[:atIdx]
domainPart := cleaned[atIdx+1:]
if len(localPart) > 64 {
return "", ErrInvalidEmail
}

// Require at least one dot in the domain and reject empty labels or leading/trailing dots/hyphens.
if !strings.Contains(domainPart, ".") ||
strings.HasPrefix(domainPart, ".") ||
strings.HasSuffix(domainPart, ".") ||
strings.HasPrefix(domainPart, "-") ||
strings.HasSuffix(domainPart, "-") {
return "", ErrInvalidEmail
}

return cleaned, nil
}
