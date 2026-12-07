package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
)

// The operations whose policies a login may tighten, and how each setting
// tightens. A setting a login leaves out inherits the floor's: it never
// switches a rule off, so a login is always at least as strict as the
// project.
const (
	loginOpPasswordSet = "auth.factor.password.set"
	loginOpUserCreate  = "user.create"
	loginOpClientAdmit = "auth.client.admit"
)

// LoginTightenableOperation reports whether a login may carry a policy for
// operation.
func LoginTightenableOperation(operation string) bool {
	switch operation {
	case loginOpPasswordSet, loginOpUserCreate, loginOpClientAdmit:
		return true
	}
	return false
}

// LoginPolicyLoosens lists the settings in which login is weaker than floor,
// sorted. floor is nil when the project has no policy for the operation, and
// then nothing a login sets can loosen it.
func LoginPolicyLoosens(operation string, floor, login []byte) ([]string, error) {
	f, l, err := decodePolicyPair(floor, login)
	if err != nil {
		return nil, err
	}
	var loosened []string
	switch operation {
	case loginOpPasswordSet:
		// max_length bounds what a user may type, which no login should
		// change from the project's: it is not a setting that tightens.
		if _, ok := l["max_length"]; ok {
			loosened = append(loosened, "max_length")
		}
		for _, setting := range []string{"min_length", "history_depth"} {
			if lv, ok := intSetting(l, setting); ok {
				if fv, ok := intSetting(f, setting); ok && lv < fv {
					loosened = append(loosened, setting)
				}
			}
		}
	case loginOpUserCreate:
		// One challenge exists; naming it is never weaker than the floor.
	case loginOpClientAdmit:
		if lh, ok := stringsSetting(l, "document_hosts"); ok {
			if fh, ok := stringsSetting(f, "document_hosts"); ok {
				for _, host := range lh {
					if !slices.Contains(fh, host) {
						loosened = append(loosened, "document_hosts")
						break
					}
				}
			}
		}
	default:
		return nil, ErrLoginInvalid(map[string]string{"operation": operation}).
			WithMessage("a login cannot tighten operation " + operation)
	}
	slices.Sort(loosened)
	return loosened, nil
}

// MergeLoginPolicy is the config a sign-in on the login is checked against:
// every setting at the stricter of floor and login. floor is nil when the
// project has no policy for the operation. The floor can rise after the
// login was saved, so the merge, not the save-time check, is what keeps a
// login from ever being weaker than the project.
func MergeLoginPolicy(operation string, floor, login []byte) ([]byte, error) {
	f, l, err := decodePolicyPair(floor, login)
	if err != nil {
		return nil, err
	}
	merged := map[string]any{}
	for k, v := range f {
		merged[k] = v
	}
	switch operation {
	case loginOpPasswordSet:
		for _, setting := range []string{"min_length", "history_depth"} {
			lv, lok := intSetting(l, setting)
			fv, fok := intSetting(f, setting)
			switch {
			case lok && (!fok || lv > fv):
				merged[setting] = lv
			case fok:
				merged[setting] = fv
			}
		}
		// A min_length above the floor's max_length cannot be satisfied, so
		// the login's minimum wins and the maximum gives way.
		if minLen, ok := intSetting(merged, "min_length"); ok {
			if maxLen, ok := intSetting(merged, "max_length"); ok && minLen > maxLen {
				merged["max_length"] = minLen
			}
		}
	case loginOpUserCreate:
		if v, ok := l["challenge"]; ok {
			merged["challenge"] = v
		}
	case loginOpClientAdmit:
		lh, lok := stringsSetting(l, "document_hosts")
		fh, fok := stringsSetting(f, "document_hosts")
		switch {
		case lok && fok:
			var both []string
			for _, host := range lh {
				if slices.Contains(fh, host) {
					both = append(both, host)
				}
			}
			if both == nil {
				both = []string{}
			}
			merged["document_hosts"] = both
		case lok:
			merged["document_hosts"] = lh
		}
	default:
		return nil, fmt.Errorf("a login cannot tighten operation %s", operation)
	}
	return json.Marshal(merged)
}

func decodePolicyPair(floor, login []byte) (map[string]any, map[string]any, error) {
	f, err := decodePolicyConfig(floor)
	if err != nil {
		return nil, nil, fmt.Errorf("floor: %w", err)
	}
	l, err := decodePolicyConfig(login)
	if err != nil {
		return nil, nil, fmt.Errorf("login: %w", err)
	}
	return f, l, nil
}

func decodePolicyConfig(raw []byte) (map[string]any, error) {
	config := map[string]any{}
	if len(bytes.TrimSpace(raw)) == 0 {
		return config, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&config); err != nil {
		return nil, err
	}
	if config == nil {
		config = map[string]any{}
	}
	return config, nil
}

func intSetting(config map[string]any, key string) (int64, bool) {
	switch v := config[key].(type) {
	case json.Number:
		n, err := v.Int64()
		return n, err == nil
	case int64:
		return v, true
	case int:
		return int64(v), true
	case float64:
		return int64(v), true
	}
	return 0, false
}

func stringsSetting(config map[string]any, key string) ([]string, bool) {
	raw, ok := config[key]
	if !ok {
		return nil, false
	}
	switch v := raw.(type) {
	case []string:
		return v, true
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			s, ok := item.(string)
			if !ok {
				return nil, false
			}
			out = append(out, s)
		}
		return out, true
	}
	return nil, false
}
