// Package policy evaluates operation policies (ADR 066). A Zitadel-defined
// template per policy declares the settings a developer may configure,
// the context the rules receive and a list of named CEL rules; a
// developer-authored instance sets some of those settings for a project.
//
// Only what an instance sets is enforced: a template carries no defaults, a
// rule is active only when the setting it reads is set, and an operation
// without an instance has no active rule. What the server enforces
// regardless of any policy, such as the maximum password length, is a domain
// guard, not a policy.
package policy

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strings"
)

//go:embed templates/*.json
var templateFS embed.FS

// Template is the Zitadel-defined half of a policy.
type Template struct {
	Name string `json:"policy"`
	// Operations lists, per operation that evaluates the policy, the rules
	// the operation evaluates. service.PolicyGates.Gate refuses an operation
	// that is not listed, so a gate always runs a known list of rules.
	Operations map[string][]string `json:"operations"`
	// Config lists the settings an instance may set. A setting the instance
	// omits switches off the rule that reads it.
	Config map[string]Setting `json:"config"`
	// ConfigRules constrain the settings among each other. They read config
	// only and are checked whenever an instance is bound: on publish, in
	// release validation and when it is resolved for an operation, never per
	// evaluation. A stored instance that fails a config rule under the
	// current template therefore fails its operation, so adding or changing
	// one needs a migration; the compatibility test makes it show up as a
	// change to testdata/settings_compat.json.
	ConfigRules []Rule `json:"config_rules,omitempty"`
	// Context is the schema of the derived values the rules receive. It
	// doubles as the CEL type environment.
	Context ContextSchema `json:"context"`
	// Rules must all hold, as far as they are active, for the operation to
	// proceed.
	Rules []Rule `json:"rules"`
}

// Setting describes one value an instance may set: its type and, for an
// integer, the bounds the server can technically support, for a string, the
// values it may take, or for an array, how much it may hold. There is no
// default: an omitted setting is off.
type Setting struct {
	Type    SettingType `json:"type"`
	Minimum *int64      `json:"minimum,omitempty"`
	Maximum *int64      `json:"maximum,omitempty"`
	// Enum lists every value a string setting may take, and a string setting
	// must have one: the longest value bounds what the cost estimator assumes
	// a string costs, which a free-form string could exceed.
	Enum []string `json:"enum,omitempty"`
	// MaxItems and MaxLength bound an array setting, which must have both:
	// how many strings it may hold, and how many bytes each may have. An
	// array is where an instance names things the server cannot list in
	// advance, such as hosts, so its strings are free-form and these bounds
	// are what keeps a rule over them within its cost estimate.
	MaxItems  *int64 `json:"max_items,omitempty"`
	MaxLength *int64 `json:"max_length,omitempty"`
}

// SettingType is the JSON type of a setting.
type SettingType string

const (
	SettingTypeInteger SettingType = "integer"
	SettingTypeBoolean SettingType = "boolean"
	SettingTypeString  SettingType = "string"
	// SettingTypeArray is a list of distinct strings, bounded by the
	// setting's MaxItems and MaxLength. An empty list is a value: a rule
	// that asks whether something is in it then holds for nothing.
	SettingTypeArray SettingType = "array"
)

// Rule is one named boolean CEL expression.
//
// A rule in [Template.Rules] reads exactly one setting, and each setting is
// read by exactly one rule. The rule's name is the key of a violation and of
// a constraint, and need not be the setting's name (ADR 066). [New] enforces
// the pairing.
type Rule struct {
	Name       string `json:"name"`
	Expression string `json:"expression"`
}

// ContextSchema is the shape of what rules receive. Keys are field names;
// values are either a type name (`int`, `bool`, `string`, `list<int>`,
// `list<bool>`, `list<string>`) or a nested ContextSchema. A rule
// referencing a field outside the schema fails to compile.
type ContextSchema map[string]any

// UnmarshalJSON keeps nested objects as ContextSchema so the tree can be
// walked with one type.
func (c *ContextSchema) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	out := make(ContextSchema, len(raw))
	for name, value := range raw {
		if len(value) > 0 && value[0] == '{' {
			var nested ContextSchema
			if err := json.Unmarshal(value, &nested); err != nil {
				return fmt.Errorf("context field %q: %w", name, err)
			}
			out[name] = nested
			continue
		}
		var typ string
		if err := json.Unmarshal(value, &typ); err != nil {
			return fmt.Errorf("context field %q: expected a type name or an object: %w", name, err)
		}
		out[name] = typ
	}
	*c = out
	return nil
}

// contextField is one leaf of a ContextSchema, addressed by its dotted path.
type contextField struct {
	path     string
	segments []string
	typ      string
}

// leaves flattens the schema into dotted paths, sorted for determinism.
func (c ContextSchema) leaves() ([]contextField, error) {
	var out []contextField
	var walk func(prefix string, schema ContextSchema) error
	walk = func(prefix string, schema ContextSchema) error {
		for name, value := range schema {
			if strings.Contains(name, ".") {
				return fmt.Errorf("context field %q: names cannot contain dots", prefix+name)
			}
			switch v := value.(type) {
			case ContextSchema:
				if err := walk(prefix+name+".", v); err != nil {
					return err
				}
			case string:
				path := prefix + name
				out = append(out, contextField{path: path, segments: strings.Split(path, "."), typ: v})
			default:
				return fmt.Errorf("context field %q: unsupported schema value %T", prefix+name, value)
			}
		}
		return nil
	}
	if err := walk("", c); err != nil {
		return nil, err
	}
	slices.SortFunc(out, func(a, b contextField) int { return strings.Compare(a.path, b.path) })
	return out, nil
}

// ParseTemplate decodes one template and checks its structure. An unknown
// key is an error, so a misspelled `config_rules` or a marker the format does
// not have (`default`, `public`) cannot be silently ignored. CEL compilation,
// and with it the checks that need the expressions, happens in [New].
func ParseTemplate(data []byte) (*Template, error) {
	if err := rejectDuplicateKeys(data); err != nil {
		return nil, fmt.Errorf("policy template: %w", err)
	}
	// json.Unmarshal in checkTemplateKeys also rejects data after the
	// template.
	if err := checkTemplateKeys(data); err != nil {
		return nil, fmt.Errorf("policy template: %w", err)
	}
	var t Template
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&t); err != nil {
		return nil, fmt.Errorf("policy template: %w", err)
	}
	if err := t.validate(); err != nil {
		return nil, fmt.Errorf("policy template %q: %w", t.Name, err)
	}
	return &t, nil
}

func (t *Template) validate() error {
	if !policyName.MatchString(t.Name) {
		return fmt.Errorf("policy %q: must be a snake_case name without dots", t.Name)
	}
	for name, setting := range t.Config {
		if !publicName.MatchString(name) {
			return fmt.Errorf("setting %q: names must be snake_case", name)
		}
		switch setting.Type {
		case SettingTypeInteger, SettingTypeBoolean:
			if len(setting.Enum) > 0 {
				return fmt.Errorf("setting %q: enum only applies to strings", name)
			}
		case SettingTypeArray:
			if len(setting.Enum) > 0 {
				return fmt.Errorf("setting %q: enum only applies to strings", name)
			}
			// Without both bounds the list, or a string in it, could be
			// larger than the cost estimate of the rule that reads it.
			if setting.MaxItems == nil || setting.MaxLength == nil {
				return fmt.Errorf("setting %q: an array setting needs max_items and max_length", name)
			}
			if *setting.MaxItems < 1 || *setting.MaxLength < 1 {
				return fmt.Errorf("setting %q: max_items and max_length must be at least 1", name)
			}
		case SettingTypeString:
			// A free-form string has no size the cost estimator could bound a
			// rule by, so a string setting lists its values.
			if len(setting.Enum) == 0 {
				return fmt.Errorf("setting %q: a string setting needs an enum of the values it may take", name)
			}
			for i, value := range setting.Enum {
				// The values reach clients in constraints and are written in
				// policy files, so they follow the wire's snake_case.
				if !publicName.MatchString(value) {
					return fmt.Errorf("setting %q: enum value %q must be snake_case", name, value)
				}
				if slices.Contains(setting.Enum[:i], value) {
					return fmt.Errorf("setting %q: duplicate enum value %q", name, value)
				}
			}
		default:
			return fmt.Errorf("setting %q: unsupported type %q", name, setting.Type)
		}
		if setting.Type != SettingTypeInteger && (setting.Minimum != nil || setting.Maximum != nil) {
			return fmt.Errorf("setting %q: bounds only apply to integers", name)
		}
		if setting.Type != SettingTypeArray && (setting.MaxItems != nil || setting.MaxLength != nil) {
			return fmt.Errorf("setting %q: max_items and max_length only apply to arrays", name)
		}
		if setting.Minimum != nil && setting.Maximum != nil && *setting.Minimum > *setting.Maximum {
			return fmt.Errorf("setting %q: minimum %d is above maximum %d", name, *setting.Minimum, *setting.Maximum)
		}
	}
	if len(t.Rules) == 0 {
		return errors.New("at least one rule is required")
	}
	seen := make(map[string]struct{}, len(t.Rules)+len(t.ConfigRules))
	for _, rules := range [][]Rule{t.Rules, t.ConfigRules} {
		for i, rule := range rules {
			if rule.Name == "" {
				return fmt.Errorf("rule %d: name is required", i)
			}
			if !publicName.MatchString(rule.Name) {
				return fmt.Errorf("rule %q: names must be snake_case", rule.Name)
			}
			if _, dup := seen[rule.Name]; dup {
				return fmt.Errorf("rule %q: duplicate name", rule.Name)
			}
			seen[rule.Name] = struct{}{}
			if strings.TrimSpace(rule.Expression) == "" {
				return fmt.Errorf("rule %q: expression is required", rule.Name)
			}
		}
	}
	// A rule no operation lists would never run, and its setting would be
	// one an instance sets to no effect.
	listed := make(map[string]struct{}, len(t.Rules))
	for operation, names := range t.Operations {
		if !operationName.MatchString(operation) {
			return fmt.Errorf("operation %q: must be dot-separated snake_case", operation)
		}
		// Once an operation evaluates only its list, an empty one would
		// allow every request.
		if len(names) == 0 {
			return fmt.Errorf("operation %q: must list at least one rule", operation)
		}
		for _, name := range names {
			if !slices.ContainsFunc(t.Rules, func(r Rule) bool { return r.Name == name }) {
				return fmt.Errorf("operation %q: %q is not a rule", operation, name)
			}
			listed[name] = struct{}{}
		}
	}
	for _, rule := range t.Rules {
		if _, ok := listed[rule.Name]; !ok {
			return fmt.Errorf("rule %q: no operation lists it", rule.Name)
		}
	}
	leaves, err := t.Context.leaves()
	if err != nil {
		return err
	}
	for _, leaf := range leaves {
		if !slices.Contains(contextTypes, leaf.typ) {
			return fmt.Errorf("context field %q: unsupported type %q, want one of %v", leaf.path, leaf.typ, contextTypes)
		}
	}
	return nil
}

// operationName is the shape of an operation: dot-separated snake_case
// (ADR 066, Naming an operation).
var operationName = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)

// policyName is the shape of a policy name: snake_case without dots, so it
// cannot be read as an operation name (ADR 066). It is the instance file name
// and the wire discriminator.
var policyName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// publicName is the shape of a setting or rule name. Both reach clients as
// keys of violations and constraints and as the suffix of login text keys,
// so they follow the wire's snake_case.
var publicName = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)

// contextTypes are the context field types the engine can both declare to
// CEL and coerce a request value into. CEL would accept more (nested lists),
// which would then fail every evaluation; they are refused here instead.
var contextTypes = []string{"int", "bool", "string", "list<int>", "list<bool>", "list<string>"}

// embeddedTemplates parses every template shipped with the server.
func embeddedTemplates() ([]*Template, error) {
	entries, err := fs.ReadDir(templateFS, "templates")
	if err != nil {
		return nil, err
	}
	out := make([]*Template, 0, len(entries))
	for _, entry := range entries {
		data, err := templateFS.ReadFile("templates/" + entry.Name())
		if err != nil {
			return nil, err
		}
		t, err := ParseTemplate(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", entry.Name(), err)
		}
		// The catalog index and the instance file name both rely on the
		// file being named after its policy.
		if want := t.Name + ".json"; entry.Name() != want {
			return nil, fmt.Errorf("%s: declares policy %q, so the file must be named %s", entry.Name(), t.Name, want)
		}
		out = append(out, t)
	}
	return out, nil
}

// clone returns a deep copy, so a caller holding the result cannot change
// the template the engine validates and evaluates against.
func (t *Template) clone() *Template {
	out := *t
	out.Config = make(map[string]Setting, len(t.Config))
	for name, setting := range t.Config {
		if setting.Minimum != nil {
			setting.Minimum = new(*setting.Minimum)
		}
		if setting.Maximum != nil {
			setting.Maximum = new(*setting.Maximum)
		}
		setting.Enum = slices.Clone(setting.Enum)
		if setting.MaxItems != nil {
			setting.MaxItems = new(*setting.MaxItems)
		}
		if setting.MaxLength != nil {
			setting.MaxLength = new(*setting.MaxLength)
		}
		out.Config[name] = setting
	}
	out.Operations = make(map[string][]string, len(t.Operations))
	for operation, names := range t.Operations {
		out.Operations[operation] = slices.Clone(names)
	}
	out.ConfigRules = slices.Clone(t.ConfigRules)
	out.Rules = slices.Clone(t.Rules)
	out.Context = t.Context.clone()
	return &out
}

func (c ContextSchema) clone() ContextSchema {
	out := maps.Clone(c)
	for name, value := range out {
		if nested, ok := value.(ContextSchema); ok {
			out[name] = nested.clone()
		}
	}
	return out
}

// checkTemplateKeys requires the struct-backed keys of a template to be
// spelled exactly. encoding/json matches field names without case, so
// DisallowUnknownFields alone accepts "Policy" or "Maximum". The context
// schema is a plain map and needs no check.
func checkTemplateKeys(data []byte) error {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(data, &doc); err != nil {
		return err
	}
	if err := exactKeys("template", doc, "policy", "operations", "config", "config_rules", "context", "rules"); err != nil {
		return err
	}
	if raw, ok := doc["config"]; ok {
		var settings map[string]map[string]json.RawMessage
		if err := json.Unmarshal(raw, &settings); err != nil {
			return fmt.Errorf("config: %w", err)
		}
		for name, setting := range settings {
			if err := exactKeys(fmt.Sprintf("setting %q", name), setting, "type", "minimum", "maximum", "enum", "max_items", "max_length"); err != nil {
				return err
			}
		}
	}
	for _, key := range []string{"rules", "config_rules"} {
		raw, ok := doc[key]
		if !ok {
			continue
		}
		var rules []map[string]json.RawMessage
		if err := json.Unmarshal(raw, &rules); err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		for i, rule := range rules {
			if err := exactKeys(fmt.Sprintf("%s[%d]", key, i), rule, "name", "expression"); err != nil {
				return err
			}
		}
	}
	return nil
}

func exactKeys(where string, obj map[string]json.RawMessage, allowed ...string) error {
	for key := range obj {
		if !slices.Contains(allowed, key) {
			return fmt.Errorf("%s: unknown field %q, want one of %v", where, key, allowed)
		}
	}
	return nil
}
