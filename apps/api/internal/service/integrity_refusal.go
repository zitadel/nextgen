package service

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/zitadel/nextgen/internal/domain"
)

var (
	integrityRequiredFields = regexp.MustCompile(`required fields \[([^\]]*)\] in user schema are missing`)
	integrityUnknownField   = regexp.MustCompile(`not a property in the user schema: "([^"]+)"`)
	integrityResourcePrefix = regexp.MustCompile(`^(schema|flow_definition|branding|idp|policy|oauth|application) (\S+): `)
	// integrityWording keeps release words out of a refusal's messages.
	integrityWording = strings.NewReplacer(
		"if the release has none", "if the project has none",
		"in the release", "in the configuration",
		"the release", "the configuration",
		"a release", "the configuration",
		"release: ", "",
		"deployment: ", "",
	)
)

// IntegrityRefusal turns a refused bundle build into the refusal a save
// answers with. ok is false for an error that is not a refusal.
func IntegrityRefusal(err error) (_ domain.Error, ok bool) {
	if bundleErr, isBundle := errors.AsType[*BundleValidationError](err); isBundle {
		var failures []domain.IntegrityFailure
		for _, failure := range bundleErr.Resources {
			handle := failure.Handle
			if handle == "" {
				handle = fmt.Sprintf("%d", failure.Index)
			}
			failures = append(failures, integrityFailures(failure.Kind.String()+"/"+handle, failure.Err)...)
		}
		return domain.ErrIntegrityWouldBreak(failures), true
	}
	de, isDomain := errors.AsType[domain.Error](err)
	if !isDomain || domain.IsServerFault(err) || !isIntegrityRefusalCode(de.Code) {
		return domain.Error{}, false
	}
	resource := "project"
	if match := integrityResourcePrefix.FindStringSubmatch(de.Message); match != nil {
		resource = match[1] + "/" + match[2]
	}
	return domain.ErrIntegrityWouldBreak(integrityFailures(resource, de)), true
}

// isIntegrityRefusalCode names the build's refusals of the content itself.
func isIntegrityRefusalCode(code string) bool {
	switch code {
	case domain.ErrReleaseInvalid(nil, nil).Code,
		domain.ErrReleaseUnresolvedReference().Code,
		domain.ErrReleaseRevisionUnpinnable("").Code:
		return true
	}
	return false
}

// integrityFailures maps one refused resource to a failure per rule it broke.
func integrityFailures(resource string, err domain.Error) []domain.IntegrityFailure {
	text := err.Message
	if details, ok := err.Details.(string); ok && details != "" {
		text = details
	}
	message := integrityWording.Replace(text)
	// The variables a deployment lacks are in its details, not its message.
	if variables, ok := err.Details.(domain.DeploymentVariablesDetails); ok && len(variables.Names) > 0 {
		message += ": " + strings.Join(variables.Names, ", ")
	}
	if match := integrityRequiredFields.FindStringSubmatch(text); match != nil {
		var failures []domain.IntegrityFailure
		for field := range strings.FieldsSeq(match[1]) {
			failures = append(failures, domain.IntegrityFailure{
				Resource: resource,
				Rule:     domain.IntegrityRuleRequiredFieldNotCollected,
				Field:    field,
				Message:  "no step collects the required field " + field,
			})
		}
		if len(failures) > 0 {
			return failures
		}
	}
	// A refusal that maps locations to what is wrong there answers one
	// failure each, so a save of files names them as the resource's own
	// endpoint would.
	if locations, ok := err.Details.(map[string]string); ok && len(locations) > 0 {
		failures := make([]domain.IntegrityFailure, 0, len(locations))
		for _, location := range slices.Sorted(maps.Keys(locations)) {
			failures = append(failures, domain.IntegrityFailure{
				Resource: resource,
				Rule:     domain.IntegrityRuleInvalid,
				Field:    location,
				Message:  message + ": " + integrityWording.Replace(locations[location]),
			})
		}
		return failures
	}
	// A refusal that lists the fields a revision may not change answers one
	// failure each.
	if fields, ok := err.Details.(map[string][]string); ok && len(fields["fields"]) > 0 {
		failures := make([]domain.IntegrityFailure, 0, len(fields["fields"]))
		for _, field := range fields["fields"] {
			failures = append(failures, domain.IntegrityFailure{
				Resource: resource,
				Rule:     domain.IntegrityRuleInvalid,
				Field:    field,
				Message:  message,
			})
		}
		return failures
	}
	failure := domain.IntegrityFailure{Resource: resource, Rule: domain.IntegrityRuleInvalid, Message: message}
	switch {
	case integrityUnknownField.MatchString(text):
		failure.Rule = domain.IntegrityRuleUnknownField
		failure.Field = integrityUnknownField.FindStringSubmatch(text)[1]
	case strings.Contains(text, "mfa_enabled: true"):
		failure.Rule = domain.IntegrityRuleSecondFactorMissing
	case err.Code == domain.ErrReleaseUnresolvedReference().Code:
		failure.Rule = domain.IntegrityRuleUnresolvedReference
	}
	return []domain.IntegrityFailure{failure}
}
