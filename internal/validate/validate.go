// Package validate holds the input rules shared by panel and agent. Every
// value that ends up in a command line, a config file or a path goes
// through one of these first.
package validate

import (
	"fmt"
	"net"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	nameRe    = regexp.MustCompile(`^[a-z][a-z0-9-]{0,22}[a-z0-9]$`)
	domainRe  = regexp.MustCompile(`^(\*\.)?([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{0,62}$`)
	envKeyRe  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)
	emailRe   = regexp.MustCompile(`^[^\s@<>"']{1,64}@[a-z0-9.-]{1,253}\.[a-z]{2,63}$`)
	dbIdentRe = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,31}$`)
	secretRe  = regexp.MustCompile(`^[A-Za-z0-9]{12,64}$`)
	relPathRe = regexp.MustCompile(`^[A-Za-z0-9._/-]{0,200}$`)
)

func Name(s string) error {
	if !nameRe.MatchString(s) {
		return fmt.Errorf("invalid name %q: 2-24 chars, a-z 0-9 and -, starting with a letter", s)
	}
	return nil
}

func Domain(s string) error {
	if len(s) > 253 || !domainRe.MatchString(s) {
		return fmt.Errorf("invalid domain %q", s)
	}
	return nil
}

func Port(p int) error {
	if p < 1 || p > 65535 {
		return fmt.Errorf("invalid port %d", p)
	}
	return nil
}

func EnvKey(s string) error {
	if !envKeyRe.MatchString(s) {
		return fmt.Errorf("invalid variable name %q", s)
	}
	return nil
}

func Email(s string) error {
	if !emailRe.MatchString(s) {
		return fmt.Errorf("invalid email %q", s)
	}
	return nil
}

// DBIdent: database / user identifiers (safe to embed in SQL unquoted).
func DBIdent(s string) error {
	if !dbIdentRe.MatchString(s) {
		return fmt.Errorf("invalid identifier %q: a-z 0-9 _, max 32", s)
	}
	return nil
}

// Secret: generated passwords (alphanumeric only, safe inside SQL quotes).
func Secret(s string) error {
	if !secretRe.MatchString(s) {
		return fmt.Errorf("password must be 12-64 letters and digits")
	}
	return nil
}

// Line rejects control characters (newline would inject config lines).
func Line(s string, max int) error {
	if len(s) > max {
		return fmt.Errorf("value too long (max %d)", max)
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("value contains control characters")
		}
	}
	return nil
}

// AbsPath requires a clean absolute path without NUL.
func AbsPath(p string) (string, error) {
	if p == "" || !filepath.IsAbs(p) || strings.ContainsRune(p, 0) {
		return "", fmt.Errorf("invalid path %q", p)
	}
	return filepath.Clean(p), nil
}

// RelPath: a sub-path such as "public" or "dist/app"; no "..".
func RelPath(p string) error {
	if !relPathRe.MatchString(p) || strings.HasPrefix(p, "/") {
		return fmt.Errorf("invalid relative path %q", p)
	}
	for _, part := range strings.Split(p, "/") {
		if part == ".." {
			return fmt.Errorf("invalid relative path %q", p)
		}
	}
	return nil
}

// IPOrCIDR accepts "1.2.3.4", "10.0.0.0/8", "::1", "2001:db8::/32".
func IPOrCIDR(s string) error {
	if net.ParseIP(s) != nil {
		return nil
	}
	if _, _, err := net.ParseCIDR(s); err == nil {
		return nil
	}
	return fmt.Errorf("invalid IP or CIDR %q", s)
}

// NoFlag rejects values that a CLI could read as an option.
func NoFlag(s string) error {
	if strings.HasPrefix(s, "-") {
		return fmt.Errorf("invalid value %q", s)
	}
	return nil
}
