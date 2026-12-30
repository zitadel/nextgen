package domain

import (
	"net/url"
	"strconv"
	"strings"
)

// ValidateOrigins applies the write rules to every origin; the first failure wins. Same pattern /
// different kind → kind_conflict. Same pattern / same kind is idempotent
// (matches AddOrigin); callers should CompactOrigins after ValidateOrigins.
func ValidateOrigins(origins []Origin) error {
	seen := make(map[string]OriginKind, len(origins))
	for _, o := range origins {
		if err := o.Validate(); err != nil {
			return err
		}
		pattern := strings.TrimSpace(o.Pattern)
		if prev, ok := seen[pattern]; ok {
			if prev != o.Kind {
				return ErrOriginKindConflict()
			}
			continue
		}
		seen[pattern] = o.Kind
	}
	return nil
}

// Validate applies the locked write rules for one origin pattern.
func (o Origin) Validate() error {
	pattern := strings.TrimSpace(o.Pattern)
	if pattern == "" || pattern != strings.ToLower(pattern) {
		return ErrOriginInvalid()
	}
	u, err := url.Parse(pattern)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ErrOriginInvalid()
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return ErrOriginInvalid()
	}
	// Reject anything beyond scheme + host[:port]: path, query, fragment, userinfo.
	if u.Opaque != "" || u.User != nil || u.Path != "" && u.Path != "/" || u.RawPath != "" ||
		u.RawQuery != "" || u.Fragment != "" {
		return ErrOriginInvalid()
	}
	// url.Parse keeps "/" as Path for "https://host/" — treat trailing slash as invalid.
	if strings.HasSuffix(pattern, "/") {
		return ErrOriginInvalid()
	}

	host := u.Hostname()
	if host == "" {
		return ErrOriginInvalid()
	}
	if port := u.Port(); port != "" {
		if _, err := strconv.ParseUint(port, 10, 16); err != nil {
			return ErrOriginInvalid()
		}
	}

	starCount := strings.Count(host, "*")
	if starCount > 1 {
		return ErrOriginInvalid()
	}
	if starCount == 1 {
		if o.Kind == OriginKindPrimary {
			return ErrOriginPrimaryNotExact()
		}
		if o.Kind != OriginKindPreview {
			return ErrOriginInvalid()
		}
		return nil
	}

	if o.Kind != OriginKindPrimary && o.Kind != OriginKindPreview {
		return ErrOriginInvalid()
	}
	return nil
}
