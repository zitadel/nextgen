package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"time"
	"unicode/utf8"

	"github.com/zitadel/nextgen/internal/crypto"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
	"github.com/zitadel/nextgen/internal/instrumentation/metrics"
	"github.com/zitadel/nextgen/internal/policy"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// PasswordGate decides whether a candidate password may be stored. Every path
// that stores a password a user or administrator chose calls it before
// hashing, so no API, SDK or journey can set one past it. The bootstrap user
// import is the exception: it stores hashes it was given, and a hash cannot be
// checked against a policy. An allowed candidate comes with the
// [PasswordCheck] the write must still hold to inside its transaction.
type PasswordGate interface {
	CheckPassword(ctx context.Context, in SetPasswordInput) (PasswordCheck, error)
}

// PasswordCheck is what an allowed check depended on that can change before
// the write. When the candidate was compared with the user's kept passwords,
// the write must replace the password that was current then; otherwise a
// change landed in between and the comparison is stale.
type PasswordCheck struct {
	// HistoryChecked is true when the candidate was compared with the user's
	// kept passwords.
	HistoryChecked bool
	// CurrentPasswordID is the id of the password that was current when the
	// candidate was compared, empty when the user had none.
	CurrentPasswordID string
}

// PasswordPolicy is the gate for [domain.OperationPasswordSet]: it resolves the
// project's instance, derives the request context from the candidate and
// evaluates the policy before the password is hashed.
type PasswordPolicy struct {
	operationGate
	history passwordHistory
	// hashers says how long a password the project's hashing method takes. Nil
	// leaves only the domain cap.
	hashers ProjectHasherResolver
}

// NewPasswordPolicy builds the gate. verifier is the deployment-wide hash
// verifier, which can check every stored hash whatever method wrote it; pool
// reads the passwords a history check compares against; hashers resolves the
// method that will hash the candidate, which bounds its length. It fails when the
// catalog has no template for [domain.PolicyPassword], so a renamed
// template stops the server at startup instead of failing every password set.
func NewPasswordPolicy(gates *PolicyGates, verifier crypto.HashVerifier, pool StatementPool, hashers ProjectHasherResolver) (*PasswordPolicy, error) {
	gate, err := gates.Gate(domain.PolicyPassword, domain.OperationPasswordSet)
	if err != nil {
		return nil, err
	}
	return &PasswordPolicy{
		operationGate: gate,
		history:       storedPasswordHistory{verifier: verifier, pool: pool},
		hashers:       hashers,
	}, nil
}

var _ PasswordGate = (*PasswordPolicy)(nil)

var _ flowengine.PasswordPolicy = (*PasswordPolicy)(nil)

// PasswordLengthBounds implements [flowengine.PasswordPolicy]: the length
// bounds of the project's policy, which a flow step that asks for a new
// password shows and checks before the gate does. Without a policy, or for a
// bound it leaves unset, the minimum is 0 and the maximum is the server's cap:
// [domain.MaxPasswordLength], or the byte limit of the project's hashing method
// when that is lower. A password of that many characters can still hold more
// bytes than the method takes, which only the gate refuses. Like the gate, it
// fails closed when the policy cannot be read. A hashing method that cannot be
// resolved only leaves its limit out: the gate still refuses every password
// then, but the step's other ways to sign up keep working.
func (p *PasswordPolicy) PasswordLengthBounds(ctx context.Context, projectID string) (minLength, maxLength int, err error) {
	bound, err := p.bind(ctx, projectID)
	if err != nil {
		return 0, 0, err
	}
	constraints, err := bound.policy.Constraints()
	if err != nil {
		return 0, 0, domain.ErrInternal(err).WithMessage("failed to read the password policy")
	}
	maxLength = domain.MaxPasswordLength
	if byteLimit, err := p.passwordByteLimit(ctx, projectID); err != nil {
		getLoggingContext(ctx, "password_policy").WarnContext(ctx, "resolving the project's password hasher failed, showing the general maximum password length",
			slog.String("project_id", projectID),
			slog.Any("error", err),
		)
	} else {
		maxLength = min(maxLength, byteLimit)
	}
	if v, set, err := intSetting(constraints.Rules, "min_length"); err != nil {
		return 0, 0, err
	} else if set {
		minLength = int(v)
	}
	if v, set, err := intSetting(constraints.Rules, "max_length"); err != nil {
		return 0, 0, err
	} else if set && int(v) < maxLength {
		maxLength = int(v)
	}
	return minLength, maxLength, nil
}

// intSetting reads an integer setting from the policy's constraints. A
// missing key is an unset rule; a present value that is not an int64 fails
// closed, because reading it as unset would drop the rule and let a password
// through.
func intSetting(rules map[string]any, name string) (value int64, set bool, err error) {
	raw, ok := rules[name]
	if !ok {
		return 0, false, nil
	}
	v, ok := raw.(int64)
	if !ok {
		return 0, false, domain.ErrInternal(fmt.Errorf("%s is %v", name, raw)).WithMessage("failed to read the password policy")
	}
	return v, true, nil
}

// passwordByteLimit is the longest password, in bytes, that the project's
// hashing method takes.
func (p *PasswordPolicy) passwordByteLimit(ctx context.Context, projectID string) (int, error) {
	if p.hashers == nil {
		return crypto.MaxPasswordBytes, nil
	}
	hasher, err := p.hashers.HasherForProject(ctx, projectID)
	if err != nil {
		return 0, err
	}
	return hasher.PasswordByteLimit(), nil
}

// CheckPassword evaluates the candidate. A denied candidate returns
// [domain.ErrUserPasswordPolicyViolation] naming every failed rule; a
// candidate over the server's cap is reported the same way, as max_length,
// so a client renders both alike. One that has few enough characters but more
// bytes than the project's hashing method takes is reported as max_bytes. A failure to resolve, bind or build the
// context fails the operation closed.
func (p *PasswordPolicy) CheckPassword(ctx context.Context, in SetPasswordInput) (PasswordCheck, error) {
	normalized := domain.NormalizePassword(in.Password)
	// An empty password is a domain guard, not a policy rule: it is refused
	// the same way whatever min_length a project sets.
	if normalized == "" {
		return PasswordCheck{}, domain.ErrUserPasswordEmpty()
	}
	length := utf8.RuneCountInString(normalized)
	byteLimit, err := p.passwordByteLimit(ctx, in.ProjectID)
	if err != nil {
		return PasswordCheck{}, err
	}
	maxLength := min(domain.MaxPasswordLength, byteLimit)
	overCap := length > maxLength || len(normalized) > byteLimit

	bound, err := p.bind(ctx, in.ProjectID)
	if err != nil {
		return PasswordCheck{}, err
	}

	// A candidate over the cap is refused whatever the history says, so it is
	// not compared: the comparison costs up to history_depth slow hashes, and
	// a kept hash that cannot be read would turn the max_length refusal into
	// an internal error.
	var check PasswordCheck
	matches := []bool{}
	if in.SelfService && !overCap {
		matches, check, err = p.historyMatches(ctx, bound.policy, in)
		if err != nil {
			return PasswordCheck{}, err
		}
	}
	decision, err := bound.evaluate(ctx, passwordSubject(in), passwordRecording(in, overCap), map[string]any{
		"candidate":       map[string]any{"length": length},
		"self_service":    in.SelfService,
		"history_matches": matches,
	})
	if err != nil {
		return PasswordCheck{}, err
	}

	// The server's cap is a domain guard: it refuses like a rule and is not
	// part of the decision that was recorded.
	violations := decision.Violations
	if overCap {
		violations = make(map[string]any, len(decision.Violations)+1)
		maps.Copy(violations, decision.Violations)
		policyMax, reported := violations["max_length"].(int64)
		switch {
		case length > maxLength && (!reported || policyMax > int64(maxLength)):
			violations["max_length"] = int64(maxLength)
		case !reported:
			violations["max_bytes"] = int64(byteLimit)
		}
	}
	if len(violations) > 0 {
		return PasswordCheck{}, domain.ErrUserPasswordPolicyViolation(violations)
	}
	return check, nil
}

// historyMatches compares the candidate with the user's kept passwords
// through p.history, current first, newest first, and only as many as the
// policy's depth. With history off it compares nothing.
func (p *PasswordPolicy) historyMatches(ctx context.Context, bound *policy.Bound, in SetPasswordInput) ([]bool, PasswordCheck, error) {
	active, err := bound.Active("history_depth")
	if err != nil {
		return nil, PasswordCheck{}, domain.ErrInternal(err).WithMessage("failed to read the password policy")
	}
	if !active {
		return []bool{}, PasswordCheck{}, nil
	}
	constraints, err := bound.Constraints()
	if err != nil {
		return nil, PasswordCheck{}, domain.ErrInternal(err).WithMessage("failed to read the password policy")
	}
	depth, set, err := intSetting(constraints.Rules, "history_depth")
	if err != nil {
		return nil, PasswordCheck{}, err
	}
	if !set || depth < 1 {
		// Reading no depth would verify nothing and let any password through.
		return nil, PasswordCheck{}, domain.ErrInternal(fmt.Errorf("history_depth is %v", constraints.Rules["history_depth"])).WithMessage("failed to read the password policy")
	}
	matches, currentID, err := p.history.matches(ctx, in, depth)
	if err != nil {
		return nil, PasswordCheck{}, err
	}
	return matches, PasswordCheck{HistoryChecked: true, CurrentPasswordID: currentID}, nil
}

// passwordHistory says, for each of the user's kept passwords up to depth,
// current first and newest first, whether the candidate matches it, and
// which password was current then ("" for none).
type passwordHistory interface {
	matches(ctx context.Context, in SetPasswordInput, depth int64) (matches []bool, currentID string, err error)
}

// storedPasswordHistory compares the candidate with the user's stored
// passwords: each comparison is a deliberately slow hash verification.
type storedPasswordHistory struct {
	verifier crypto.HashVerifier
	pool     StatementPool
}

func (h storedPasswordHistory) matches(ctx context.Context, in SetPasswordInput, depth int64) ([]bool, string, error) {
	stmts := h.pool.Statements()
	var (
		kept      []*domain.UserPassword
		currentID string
	)
	current, err := stmts.GetUserPassword(ctx, database.And(
		database.Equal(database.Col(domain.UserPasswordFieldProjectID), in.ProjectID),
		database.Equal(database.Col(domain.UserPasswordFieldUserID), in.UserID),
	))
	if _, none := errors.AsType[*database.NoRowFoundError](err); err != nil && !none {
		return nil, "", domain.ErrInternal(err).WithMessage("failed to read the current password")
	}
	if err == nil {
		currentID = current.ID
		kept = append(kept, current)
		if depth > 1 {
			previous, err := stmts.GetUserPasswordHistory(ctx, in.ProjectID, in.UserID)
			if err != nil {
				return nil, "", domain.ErrInternal(err).WithMessage("failed to read the password history")
			}
			kept = append(kept, previous...)
		}
	}

	// A hash that cannot be verified is not "different": reading it as a
	// mismatch would let that password be reused. Only a real mismatch and a
	// hash above the limits count as no match; anything else fails the set
	// closed.
	candidate := domain.NormalizePassword(in.Password)
	matches := make([]bool, 0, min(int64(len(kept)), depth))
	for _, pw := range kept[:min(int64(len(kept)), depth)] {
		// A span per kept hash, so each one's limiter wait is its own.
		verifyCtx, end := startSpan(ctx, "password.Verify")
		start := time.Now()
		err := pw.EncodedHash.Verify(verifyCtx, candidate, h.verifier)
		spanErr := err
		if errors.Is(spanErr, crypto.ErrHashMismatch) {
			spanErr = nil // the expected answer for an older password
		}
		end(&spanErr)
		metrics.RecordPasswordVerification(ctx, metrics.PasswordHistory, passwordResult(domain.Hashed{}, err), time.Since(start))
		switch {
		case err == nil:
			matches = append(matches, true)
		case errors.Is(err, crypto.ErrHashMismatch):
			matches = append(matches, false)
		case errors.Is(err, crypto.ErrBoundsError):
			// Above the limits, so no sign-in accepts it either. Failing here
			// would keep the user from replacing it.
			matches = append(matches, false)
		case errors.Is(err, crypto.ErrHashingBusy):
			// Not a verdict on the password either way: the client retries.
			return nil, "", domain.ErrUserPasswordHashingBusy().WithParent(err)
		default:
			return nil, "", domain.ErrInternal(err).WithMessage("failed to compare with a kept password")
		}
	}
	return matches, currentID, nil
}

// passwordSubject is the user a password decision concerns. A new user does
// not exist when the gate decides, so a sign-up names none.
func passwordSubject(in SetPasswordInput) decisionSubject {
	if in.NewUser {
		return decisionSubject{}
	}
	return decisionSubject{userID: in.UserID, confirmed: in.SelfService}
}

func passwordRecording(in SetPasswordInput, overCap bool) decisionRecording {
	switch {
	case in.EarlyCheck:
		return recordNothing
	case overCap:
		// The server's cap refuses the candidate whatever the policy says.
		return recordDenial
	default:
		return recordDecision
	}
}
