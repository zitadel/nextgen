package policy

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/common/types"
	"cel.dev/cel-go/common/types/ref"
	"cel.dev/cel-go/ext"

	"github.com/zitadel/nextgen/internal/domain"
)

// The decision rules of an API's actions (contracts
// docs/design/api/agent-authority.md §3). A rule's `when` is CEL over the
// call's context, its caller and the action, compiled with the engine's
// limits; the first rule that matches decides and no match denies.

var (
	// ErrInvalidDecisionAction is returned for an action whose declaration
	// cannot be decided: a bad name, context type or rule.
	ErrInvalidDecisionAction = errors.New("policy: invalid decision action")
	// ErrDecisionContext is returned when a call's context does not fit the
	// action: an undeclared key, a value of the wrong type, or a key a
	// matching rule reads that the call did not send.
	ErrDecisionContext = errors.New("policy: decision context does not fit the action")
)

const (
	// MaxDecisionRules caps the rules of one action.
	MaxDecisionRules = 32
	// MaxDecisionContextKeys caps the context keys of one action.
	MaxDecisionContextKeys = 32
	// MaxDecisionApprovals caps the approvals one ask may require.
	MaxDecisionApprovals = 5
	// MaxDecisionStringLength caps a context string the API sends. The
	// static estimate assumes strings of [Limits.MaxListSize]; the runtime
	// cost limit still bounds a rule over a longer one.
	MaxDecisionStringLength = 1024
	// MaxDecisionRelationChecks caps the different relations the rules of
	// one decision may check with allowed(). A repeated question is
	// answered once.
	MaxDecisionRelationChecks = 8
)

var (
	decisionActionName = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,99}$`)
	decisionRuleName   = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,63}$`)
	decisionContextKey = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
)

// The variables a rule sees.
const (
	decisionContextVar  = "context"
	decisionCallerVar   = "caller"
	decisionActionVar   = "action"
	decisionResourceVar = "resource"
	// decisionAllowedFunc is allowed(relation, object): whether the caller
	// holds relation on object in the project's authorization model
	// (on-ramp.md §5). Its answer depends on stored relations, so it is
	// bound per decision.
	decisionAllowedFunc = "allowed"
)

// ErrDecisionRelation is returned when a rule's allowed() cannot be answered:
// the project has no authorization model, the question does not fit it, the
// object is malformed, or the rules check too many relations. It fails the
// decision rather than answering false, so a rule such as !allowed(...)
// never matches by mistake.
var ErrDecisionRelation = errors.New("policy: allowed() cannot be answered")

// AllowedFunc answers allowed(relation, object) for the caller of one
// decision. An error it returns that wraps [ErrDecisionRelation] is the
// caller's or the rule's fault; any other is a server fault.
type AllowedFunc func(ctx context.Context, relation, object string) (bool, error)

// RelationCheck is one allowed() a decision's rules asked, with its answer.
type RelationCheck struct {
	Relation string
	Object   string
	Allowed  bool
}

// DecisionInput is what one decision runs its rules over.
type DecisionInput struct {
	Caller DecisionCaller
	// Context is what [DecisionRules.CheckContext] returned.
	Context map[string]any
	// Resource is the call's resource; empty when it sent none.
	Resource string
	// Allowed answers allowed(); nil fails a rule that calls it.
	Allowed AllowedFunc
}

// DecisionCaller is who asks, as Zitadel verified it from the token.
type DecisionCaller struct {
	// UserID is the user acted for; for an agent acting as itself, its
	// client ID.
	UserID   string
	ClientID string
	// Delegated is true when someone acts for the user.
	Delegated bool
	Scopes    []string
}

// DecisionMatch is the rule that decided a call.
type DecisionMatch struct {
	// Rule is the rule's name; empty when no rule matched.
	Rule string
	// Decide is allow, deny or ask; deny when no rule matched.
	Decide string
	// Approvals is how many people must approve an ask.
	Approvals int
	// Relations are the relations the rules checked with allowed(), in the
	// order they were first asked, each once.
	Relations []RelationCheck
}

// DecisionRules is one action compiled, ready to decide calls.
type DecisionRules struct {
	api     string
	action  string
	context map[string]string
	rules   []compiledDecisionRule
}

type compiledDecisionRule struct {
	domain.DecisionRule
	// program is nil for a rule without `when`.
	program cel.Program
	// contextReads are the context keys the rule reads, sorted.
	contextReads []string
	// readsResource is true when the rule reads resource.
	readsResource bool
}

// CompileDecisionActions checks every action of one API: unique, valid
// names, context types, rules, and every `when` compiled within the limits.
// applyLoginConfig runs it so a rule the server cannot decide is refused
// when it is written, not at the first call.
func CompileDecisionActions(api string, actions []domain.DecisionAction) error {
	seen := make(map[string]struct{}, len(actions))
	for _, action := range actions {
		if _, dup := seen[action.Name]; dup {
			return fmt.Errorf("%w: action %q is declared twice", ErrInvalidDecisionAction, action.Name)
		}
		seen[action.Name] = struct{}{}
		if _, err := CompileDecisionAction(api, action); err != nil {
			return err
		}
	}
	return nil
}

// CompileDecisionAction compiles one action of the API with the given
// identifier.
func CompileDecisionAction(api string, action domain.DecisionAction) (*DecisionRules, error) {
	limits := DefaultLimits()
	invalid := func(format string, args ...any) error {
		return fmt.Errorf("%w: action %q: %s", ErrInvalidDecisionAction, action.Name, fmt.Sprintf(format, args...))
	}
	if !decisionActionName.MatchString(action.Name) {
		return nil, fmt.Errorf("%w: action name %q must match [a-z][a-z0-9_.-]* and be at most 100 characters", ErrInvalidDecisionAction, action.Name)
	}
	if len(action.Context) > MaxDecisionContextKeys {
		return nil, invalid("declares %d context keys, at most %d", len(action.Context), MaxDecisionContextKeys)
	}
	opts := []cel.EnvOption{
		ext.Strings(ext.StringsVersion(5)),
		ext.Lists(ext.ListsVersion(3)),
		cel.CrossTypeNumericComparisons(true),
		cel.Variable(decisionCallerVar+".user_id", cel.StringType),
		cel.Variable(decisionCallerVar+".client_id", cel.StringType),
		cel.Variable(decisionCallerVar+".delegated", cel.BoolType),
		cel.Variable(decisionCallerVar+".scopes", cel.ListType(cel.StringType)),
		cel.Variable(decisionActionVar+".name", cel.StringType),
		cel.Variable(decisionActionVar+".api", cel.StringType),
		cel.Variable(decisionResourceVar, cel.StringType),
		cel.Function(decisionAllowedFunc,
			cel.Overload("allowed_string_string", []*cel.Type{cel.StringType, cel.StringType}, cel.BoolType,
				cel.LateFunctionBinding())),
	}
	keys := make([]string, 0, len(action.Context))
	for key := range action.Context {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		if !decisionContextKey.MatchString(key) {
			return nil, invalid("context key %q must match [a-z][a-z0-9_]* and be at most 64 characters", key)
		}
		typ, err := decisionContextType(action.Context[key])
		if err != nil {
			return nil, invalid("context key %q: %v", key, err)
		}
		opts = append(opts, cel.Variable(decisionContextVar+"."+key, typ))
	}
	env, err := cel.NewEnv(opts...)
	if err != nil {
		return nil, fmt.Errorf("policy: decision environment: %w", err)
	}
	if len(action.Rules) == 0 {
		return nil, invalid("has no rules; add one, such as {\"name\": \"default\", \"decide\": \"deny\"}")
	}
	if len(action.Rules) > MaxDecisionRules {
		return nil, invalid("has %d rules, at most %d", len(action.Rules), MaxDecisionRules)
	}
	out := &DecisionRules{api: api, action: action.Name, context: action.Context}
	names := make(map[string]struct{}, len(action.Rules))
	for i, rule := range action.Rules {
		if !decisionRuleName.MatchString(rule.Name) {
			return nil, invalid("rule %d: name %q must match [a-z][a-z0-9_.-]* and be at most 64 characters", i, rule.Name)
		}
		if _, dup := names[rule.Name]; dup {
			return nil, invalid("rule %q is declared twice", rule.Name)
		}
		names[rule.Name] = struct{}{}
		switch rule.Decide {
		case domain.DecideAllow, domain.DecideDeny:
			if rule.Approvals != nil {
				return nil, invalid("rule %q: approvals belong to a rule that decides ask", rule.Name)
			}
		case domain.DecideAsk:
			if n := rule.RequiredApprovals(); n < 1 || n > MaxDecisionApprovals {
				return nil, invalid("rule %q: approvals must be 1 to %d, got %d", rule.Name, MaxDecisionApprovals, n)
			}
		default:
			return nil, invalid("rule %q: decide must be allow, deny or ask, got %q", rule.Name, rule.Decide)
		}
		if i > 0 && out.rules[i-1].program == nil {
			return nil, invalid("rule %q can never match: rule %q before it has no when and always matches", rule.Name, out.rules[i-1].Name)
		}
		compiled := compiledDecisionRule{DecisionRule: rule}
		if strings.TrimSpace(rule.When) != "" {
			cr, err := compileRule(env, Rule{Name: rule.Name, Expression: rule.When}, limits)
			if err != nil {
				return nil, invalid("%v", err)
			}
			compiled.program = cr.program
			for _, ref := range cr.contextReads {
				if key, ok := strings.CutPrefix(ref, decisionContextVar+"."); ok {
					compiled.contextReads = append(compiled.contextReads, key)
				}
				if ref == decisionResourceVar {
					compiled.readsResource = true
				}
			}
		}
		out.rules = append(out.rules, compiled)
	}
	return out, nil
}

func decisionContextType(name string) (*cel.Type, error) {
	switch name {
	case domain.DecisionContextString:
		return cel.StringType, nil
	case domain.DecisionContextNumber:
		return cel.DoubleType, nil
	case domain.DecisionContextBoolean:
		return cel.BoolType, nil
	}
	return nil, fmt.Errorf("type must be string, number or boolean, got %q", name)
}

// CheckContext checks a call's context against the action's declaration and
// returns it typed: numbers as float64. An undeclared key or a value of the
// wrong type is [ErrDecisionContext]. Only declared keys come back, so what
// is recorded is what the action declares.
func (d *DecisionRules) CheckContext(callContext map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(callContext))
	keys := make([]string, 0, len(callContext))
	for key := range callContext {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		value := callContext[key]
		typ, ok := d.context[key]
		if !ok {
			return nil, fmt.Errorf("%w: %q is not a context key of action %q", ErrDecisionContext, key, d.action)
		}
		switch typ {
		case domain.DecisionContextString:
			s, ok := value.(string)
			if !ok {
				return nil, fmt.Errorf("%w: %q must be a string", ErrDecisionContext, key)
			}
			if len(s) > MaxDecisionStringLength {
				return nil, fmt.Errorf("%w: %q is longer than %d bytes", ErrDecisionContext, key, MaxDecisionStringLength)
			}
			out[key] = s
		case domain.DecisionContextNumber:
			n, ok := toFloat64(value)
			if !ok || math.IsNaN(n) || math.IsInf(n, 0) {
				return nil, fmt.Errorf("%w: %q must be a number", ErrDecisionContext, key)
			}
			out[key] = n
		case domain.DecisionContextBoolean:
			b, ok := value.(bool)
			if !ok {
				return nil, fmt.Errorf("%w: %q must be a boolean", ErrDecisionContext, key)
			}
			out[key] = b
		}
	}
	return out, nil
}

func toFloat64(value any) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case int32:
		return float64(v), true
	case interface{ Float64() (float64, error) }: // json.Number
		f, err := v.Float64()
		return f, err == nil
	}
	return 0, false
}

// Decide runs the rules in order over a context [DecisionRules.CheckContext]
// returned. The first rule that matches decides; when none does, the answer
// is deny with no rule. A rule that reads a key the call did not send, or
// resource when it sent none, is [ErrDecisionContext]: it fails closed
// rather than being skipped. A rule whose allowed() cannot be answered is
// [ErrDecisionRelation].
func (d *DecisionRules) Decide(ctx context.Context, in DecisionInput) (DecisionMatch, error) {
	if d == nil {
		return DecisionMatch{}, errors.New("policy: decision rules not compiled")
	}
	caller := in.Caller
	vars := map[string]any{
		decisionCallerVar + ".user_id":   caller.UserID,
		decisionCallerVar + ".client_id": caller.ClientID,
		decisionCallerVar + ".delegated": caller.Delegated,
		decisionCallerVar + ".scopes":    append([]string{}, caller.Scopes...),
		decisionActionVar + ".name":      d.action,
		decisionActionVar + ".api":       d.api,
		decisionResourceVar:              in.Resource,
	}
	for key, value := range in.Context {
		vars[decisionContextVar+"."+key] = value
	}
	checks := &relationChecks{ctx: ctx, allowed: in.Allowed}
	activation, err := cel.FunctionVars(vars, map[string]cel.LateBoundFunction{
		decisionAllowedFunc: checks.call,
	})
	if err != nil {
		return DecisionMatch{}, fmt.Errorf("policy: decision activation: %w", err)
	}
	for _, rule := range d.rules {
		if rule.program != nil {
			for _, key := range rule.contextReads {
				if _, ok := in.Context[key]; !ok {
					return DecisionMatch{}, fmt.Errorf("%w: rule %q reads %q, which the call did not send", ErrDecisionContext, rule.Name, key)
				}
			}
			if rule.readsResource && in.Resource == "" {
				return DecisionMatch{}, fmt.Errorf("%w: rule %q reads resource, which the call did not send", ErrDecisionContext, rule.Name)
			}
			out, _, err := rule.program.ContextEval(ctx, activation)
			if checks.err != nil {
				return DecisionMatch{}, fmt.Errorf("rule %q: %w", rule.Name, checks.err)
			}
			if err != nil {
				return DecisionMatch{}, fmt.Errorf("policy: rule %q: %w", rule.Name, err)
			}
			matched, ok := out.Value().(bool)
			if !ok {
				return DecisionMatch{}, fmt.Errorf("policy: rule %q returned %s, expected bool", rule.Name, out.Type())
			}
			if !matched {
				continue
			}
		}
		match := DecisionMatch{Rule: rule.Name, Decide: rule.Decide, Relations: checks.asked}
		if rule.Decide == domain.DecideAsk {
			match.Approvals = rule.RequiredApprovals()
		}
		return match, nil
	}
	return DecisionMatch{Decide: domain.DecideDeny, Relations: checks.asked}, nil
}

// relationChecks answers the allowed() calls of one decision, each question
// once, and keeps the first error, which fails the decision.
type relationChecks struct {
	ctx     context.Context
	allowed AllowedFunc
	asked   []RelationCheck
	err     error
}

func (c *relationChecks) call(_ string, args ...ref.Val) ref.Val {
	if c.err != nil {
		return types.NewErr("%v", c.err)
	}
	relation, okRelation := args[0].Value().(string)
	object, okObject := args[1].Value().(string)
	if !okRelation || !okObject {
		return types.NewErr("allowed() takes two strings")
	}
	for _, check := range c.asked {
		if check.Relation == relation && check.Object == object {
			return types.Bool(check.Allowed)
		}
	}
	fail := func(err error) ref.Val {
		c.err = err
		return types.NewErr("%v", err)
	}
	if c.allowed == nil {
		return fail(fmt.Errorf("%w: this decision cannot check relations", ErrDecisionRelation))
	}
	if len(c.asked) >= MaxDecisionRelationChecks {
		return fail(fmt.Errorf("%w: the rules check more than %d relations", ErrDecisionRelation, MaxDecisionRelationChecks))
	}
	allowed, err := c.allowed(c.ctx, relation, object)
	if err != nil {
		return fail(err)
	}
	c.asked = append(c.asked, RelationCheck{Relation: relation, Object: object, Allowed: allowed})
	return types.Bool(allowed)
}

// Action is the name of the compiled action.
func (d *DecisionRules) Action() string { return d.action }
