package carddata

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
)

const (
	SlugMaxLen    = 40
	SlugSuffixLen = 6
	MaxSlugTries  = 5
)

func slugBaseFromEmail(email string) string {
	at := strings.Index(email, "@")
	if at <= 0 {
		return ""
	}
	return slugifyLatin(email[:at])
}

func slugifyLatin(raw string) string {
	raw = strings.ToLower(raw)
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
		case r == '-' || r == '_' || r == '.' || r == '+':
			b.WriteByte('-')
		}
	}
	s := collapseDashes(b.String())
	s = strings.Trim(s, "-")
	if len(s) > SlugMaxLen {
		s = strings.Trim(s[:SlugMaxLen], "-")
	}
	return s
}

func collapseDashes(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	prevDash := false
	for _, r := range s {
		if r == '-' {
			if !prevDash {
				b.WriteByte('-')
			}
			prevDash = true
		} else {
			b.WriteRune(r)
			prevDash = false
		}
	}
	return b.String()
}

func randomSlugSuffix() string {
	buf := make([]byte, SlugSuffixLen)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)[:SlugSuffixLen]
}