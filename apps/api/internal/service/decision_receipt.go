package service

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/go-jose/go-jose/v4"

	"github.com/zitadel/nextgen/internal/domain"
)

// DecisionReceiptType is the JOSE `typ` of a decision receipt. Every access
// token verifier demands `at+jwt`, so no API takes a receipt as a token.
const DecisionReceiptType = "decision-receipt+jwt"

// DecisionReceipts signs a decision's receipt (docs/design/api/agent-
// authority.md §3, Receipts): the record of what Zitadel answered, which
// anyone checks with the project's JWKS without calling Zitadel. It is
// signed when read and never stored; the authz events stay the record.
type DecisionReceipts struct {
	keys   KeyService
	issuer func(projectID string) string
}

// NewDecisionReceipts signs with the project's token signing keys; issuer
// names a project's back-channel issuer, the `iss` of its receipts.
func NewDecisionReceipts(keys KeyService, issuer func(projectID string) string) *DecisionReceipts {
	return &DecisionReceipts{keys: keys, issuer: issuer}
}

// decisionReceiptClaims are a receipt's claims. It has no exp, sub or scope:
// a record that stays verifiable after the decision lapses, not a credential.
type decisionReceiptClaims struct {
	Issuer        string                     `json:"iss"`
	Audience      string                     `json:"aud"`
	ID            string                     `json:"jti"`
	Action        string                     `json:"action"`
	Decision      string                     `json:"decision"`
	Rule          string                     `json:"rule,omitempty"`
	Reason        domain.DecisionReason      `json:"reason"`
	Caller        domain.DecisionCallerChain `json:"caller"`
	Resource      string                     `json:"resource,omitempty"`
	ContextSHA256 string                     `json:"context_sha256"`
	Approvals     []decisionReceiptAnswer    `json:"approvals"`
	IssuedAt      int64                      `json:"iat"`
	ValidUntil    int64                      `json:"valid_until,omitempty"`
}

type decisionReceiptAnswer struct {
	ApproverID string `json:"approver_id"`
	Answer     string `json:"answer"`
	Method     string `json:"method"`
	AnsweredAt int64  `json:"answered_at"`
}

// receiptOf is what a decision's receipt records, or false while it is an
// open ask, which has none. An ask records the answer it came to: allow once
// granted, deny once declined or expired. iat is when it was answered, so
// every read of one decision signs the same claims.
func receiptOf(d *domain.Decision, answers []*domain.ApprovalAnswer, issuer string) (decisionReceiptClaims, bool, error) {
	claims := decisionReceiptClaims{
		Issuer:    issuer,
		Audience:  d.API,
		ID:        d.ID,
		Action:    d.Action,
		Rule:      d.Rule,
		Reason:    d.Reason,
		Caller:    d.Caller,
		Resource:  d.Resource,
		Approvals: make([]decisionReceiptAnswer, 0, len(answers)),
	}
	answered := d.CreatedAt
	switch {
	case d.Decision != domain.DecideAsk:
		claims.Decision = d.Decision
	case d.ApprovalStatus == domain.ApprovalStatusGranted:
		claims.Decision = domain.DecideAllow
	case d.ApprovalStatus == domain.ApprovalStatusDeclined:
		claims.Decision = domain.DecideDeny
	case d.ApprovalStatus == domain.ApprovalStatusExpired:
		claims.Decision = domain.DecideDeny
		answered = d.ExpiresAt
	default:
		return decisionReceiptClaims{}, false, nil
	}
	for _, answer := range answers {
		claims.Approvals = append(claims.Approvals, decisionReceiptAnswer{
			ApproverID: answer.ApproverID,
			Answer:     answer.Answer,
			Method:     answer.Method,
			AnsweredAt: answer.CreatedAt.Unix(),
		})
		// The answer that closed the approval answered the decision.
		if d.ApprovalStatus != domain.ApprovalStatusExpired && answer.CreatedAt.After(answered) {
			answered = answer.CreatedAt
		}
	}
	claims.IssuedAt = answered.Unix()
	if claims.Decision == domain.DecideAllow {
		claims.ValidUntil = d.ExpiresAt.Unix()
	}
	digest, err := ContextSHA256(d.Context)
	if err != nil {
		return decisionReceiptClaims{}, false, err
	}
	claims.ContextSHA256 = digest
	return claims, true, nil
}

// Sign returns the receipt of d, whose approval answers are answers, or ""
// while d is an open ask.
func (r *DecisionReceipts) Sign(ctx context.Context, d *domain.Decision, answers []*domain.ApprovalAnswer) (_ string, err error) {
	ctx, end := startSpan(ctx, "DecisionReceipts.Sign")
	defer end(&err)
	claims, ok, err := receiptOf(d, answers, r.issuer(d.ProjectID))
	if err != nil || !ok {
		return "", err
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", domain.ErrInternal(err).WithMessage("failed to write the decision's receipt")
	}
	signer, err := r.keys.GetProjectSigner(ctx, d.ProjectID, domain.SigningKeyPurposeToken, (&jose.SignerOptions{}).WithType(DecisionReceiptType))
	if err != nil {
		return "", err
	}
	signed, err := signer.Sign(payload)
	if err != nil {
		return "", domain.ErrInternal(err).WithMessage("failed to sign the decision's receipt")
	}
	return signed.CompactSerialize()
}

// ContextSHA256 is the receipt's context_sha256: SHA-256, base64url without
// padding, of context as RFC 8785 (JCS) canonical JSON.
func ContextSHA256(context map[string]any) (string, error) {
	var b strings.Builder
	if err := writeCanonical(&b, context); err != nil {
		return "", domain.ErrInternal(err).WithMessage("failed to canonicalize the decision's context")
	}
	sum := sha256.Sum256([]byte(b.String()))
	return base64.RawURLEncoding.EncodeToString(sum[:]), nil
}

// writeCanonical writes v as RFC 8785 canonical JSON: object members sorted
// by their names' UTF-16 code units, strings escaped as ECMAScript's
// JSON.stringify does, numbers as ECMAScript's Number.prototype.toString.
func writeCanonical(b *strings.Builder, v any) error {
	switch v := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(v))
	case string:
		writeCanonicalString(b, v)
	case json.Number:
		f, err := v.Float64()
		if err != nil {
			return err
		}
		return writeCanonicalNumber(b, f)
	case float64:
		return writeCanonicalNumber(b, v)
	case int:
		return writeCanonicalNumber(b, float64(v))
	case int64:
		return writeCanonicalNumber(b, float64(v))
	case []any:
		b.WriteByte('[')
		for i, item := range v {
			if i > 0 {
				b.WriteByte(',')
			}
			if err := writeCanonical(b, item); err != nil {
				return err
			}
		}
		b.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(v))
		for key := range v {
			keys = append(keys, key)
		}
		slices.SortFunc(keys, func(a, b string) int {
			return slices.Compare(utf16.Encode([]rune(a)), utf16.Encode([]rune(b)))
		})
		b.WriteByte('{')
		for i, key := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			writeCanonicalString(b, key)
			b.WriteByte(':')
			if err := writeCanonical(b, v[key]); err != nil {
				return err
			}
		}
		b.WriteByte('}')
	default:
		return fmt.Errorf("a %T has no canonical JSON", v)
	}
	return nil
}

func writeCanonicalString(b *strings.Builder, s string) {
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
}

// writeCanonicalNumber writes f as ECMAScript's Number.prototype.toString
// does (RFC 8785 §3.2.2.3): integers below 1e21 in full, the shortest
// round-trip digits otherwise, exponents without leading zeros.
func writeCanonicalNumber(b *strings.Builder, f float64) error {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return fmt.Errorf("%v has no JSON form", f)
	}
	if f == 0 {
		b.WriteByte('0')
		return nil
	}
	abs := math.Abs(f)
	if abs >= 1e-6 && abs < 1e21 {
		b.WriteString(strconv.FormatFloat(f, 'f', -1, 64))
		return nil
	}
	mantissa, exponent, _ := strings.Cut(strconv.FormatFloat(f, 'e', -1, 64), "e")
	n, err := strconv.Atoi(exponent)
	if err != nil {
		return err
	}
	sign := "+"
	if n < 0 {
		sign, n = "-", -n
	}
	b.WriteString(mantissa + "e" + sign + strconv.Itoa(n))
	return nil
}
