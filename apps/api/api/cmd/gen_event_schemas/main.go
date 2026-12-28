// gen_event_schemas generates per-event-type OpenAPI schemas, the Event oneOf
// union with discriminator mapping, and a webhook per event type from
// domain.EventType constants.
//
// The webhooks describe what the event shipper POSTs to a webhook sink (ADR
// 049): one event per request, its body the event as GET /events returns it.
// The spec root lists them by hand, like its paths, and the generator fails
// until that list names exactly the domain's event types.
//
// Paths are relative to this generator:
//   - Domain: ../../../internal/domain/event.go
//   - Output: ../../openapi/endpoints/events/
//   - Spec root, checked: ../../openapi/openapi-spec.yaml
package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"
)

// payloadByEventType maps every domain EventType string constant to a payload
// schema file under endpoints/events/payloads/. Shared payloads are intentional.
var payloadByEventType = map[string]string{
	"request.api": "request-api-payload.yaml",

	"project.created": "project-payload.yaml",
	"project.updated": "project-payload.yaml",
	"project.deleted": "empty-event-payload.yaml",
	"project.expired": "project-expired-payload.yaml",

	"user.created":       "user-created-payload.yaml",
	"user.create.failed": "user-create-failed-payload.yaml",
	"user.updated":       "user-updated-payload.yaml",
	"user.deleted":       "empty-event-payload.yaml",
	"user.deactivated":   "user-deactivated-payload.yaml",

	"team.created":            "team-payload.yaml",
	"team.updated":            "team-payload.yaml",
	"team.deactivated":        "empty-event-payload.yaml",
	"team.membership.updated": "team-membership-updated-payload.yaml",

	"authz.delegation.created": "authz-delegation-created-payload.yaml",
	"authz.delegation.revoked": "authz-delegation-revoked-payload.yaml",

	"auth.token.issued":  "auth-token-issued-payload.yaml",
	"auth.token.revoked": "auth-token-revoked-payload.yaml",

	"session.established": "session-established-payload.yaml",
	"session.deleted":     "session-deleted-payload.yaml",
	"session.expired":     "empty-event-payload.yaml",

	"flow.signup_challenge.issued":   "empty-event-payload.yaml",
	"flow.signup_challenge.consumed": "empty-event-payload.yaml",
	"auth.attempt.created":           "empty-event-payload.yaml",
	"auth.attempt.handed_off":        "empty-event-payload.yaml",
	"auth.check.failed":              "auth-check-payload.yaml",
	"auth.check.succeeded":           "auth-check-payload.yaml",
	"auth.request.created":           "auth-request-created-payload.yaml",
	"auth.request.exchange.failed":   "auth-request-exchange-failed-payload.yaml",
	"auth.request.refused":           "auth-request-refused-payload.yaml",
	"auth.consent.granted":           "auth-consent-granted-payload.yaml",

	"auth.sso.authorization.failed": "auth-check-payload.yaml",
	"auth.sso.exchange.succeeded":   "auth-check-payload.yaml",
	"auth.sso.exchange.failed":      "auth-check-payload.yaml",

	"flowdef.created": "flowdef-payload.yaml",
	"flowdef.updated": "flowdef-payload.yaml",
	"flowdef.deleted": "empty-event-payload.yaml",

	"schema.created": "schema-created-payload.yaml",

	"branding.created": "branding-created-payload.yaml",

	"oauth_settings.created": "oauth-settings-created-payload.yaml",

	"policy.created": "policy-payload.yaml",
	"policy.updated": "policy-payload.yaml",

	"policy.evaluate.denied":  "policy-decision-payload.yaml",
	"policy.evaluate.allowed": "policy-decision-payload.yaml",

	"release.created": "release-created-payload.yaml",
	"release.revoked": "release-revoked-payload.yaml",

	"application.created":               "application-payload.yaml",
	"application.updated":               "application-payload.yaml",
	"application.client_secret.rotated": "application-payload.yaml",

	"connection.created": "connection-payload.yaml",
	"connection.updated": "connection-payload.yaml",

	"connection.identity_link.created": "connection-identity-link-created-payload.yaml",
	"connection.identity_link.deleted": "connection-identity-link-deleted-payload.yaml",

	"deployment.created": "deployment-created-payload.yaml",

	"origin.added":   "origin-payload.yaml",
	"origin.removed": "origin-payload.yaml",

	"variable.set":     "variable-set-payload.yaml",
	"variable.removed": "variable-removed-payload.yaml",

	"preview.removed": "empty-event-payload.yaml",

	"role_assignment.created": "role-assignment-payload.yaml",
	"role_assignment.deleted": "role-assignment-payload.yaml",

	"invitation.created":   "invitation-created-payload.yaml",
	"invitation.accepted":  "invitation-accepted-payload.yaml",
	"invitation.rejected":  "invitation-rejected-payload.yaml",
	"invitation.cancelled": "invitation-cancelled-payload.yaml",

	"auth.factor.password.set":               "auth-factor-payload.yaml",
	"auth.factor.passkey.enrolled":           "auth-factor-payload.yaml",
	"auth.factor.passkey.removed":            "auth-factor-payload.yaml",
	"auth.factor.passkey.renamed":            "auth-factor-payload.yaml",
	"auth.factor.passkey.enrollment_refused": "auth-factor-passkey-enrollment-refused-payload.yaml",

	"claim.challenge_created": "claim-challenge-created-payload.yaml",
	"claim.completed":         "claim-completed-payload.yaml",

	"cell.created":   "cell-created-payload.yaml",
	"cell.joined":    "cell-key-payload.yaml",
	"cell.key_added": "cell-key-payload.yaml",
}

// webhookTag groups the webhooks; the spec root declares it.
const webhookTag = "Event Webhooks"

// eventStatus says whether anything emits an event type, as the Path A/B,
// Retired, and Contracted sections of docs/design/api/events-catalog.md record.
type eventStatus int

const (
	statusLive eventStatus = iota
	// statusRetired: no producer any more; kept so stored rows decode.
	statusRetired
	// statusContracted: the contract is published before its producer lands.
	statusContracted
)

// webhookDoc is what an event type's webhook page says beyond its schema.
type webhookDoc struct {
	// description says what happened, for someone receiving the event.
	description string
	status      eventStatus
}

// webhookByEventType documents the webhook of every domain EventType constant.
var webhookByEventType = map[string]webhookDoc{
	"request.api": {description: "An API request in the project completed. One event per request; " +
		"the health, liveness, and readiness probes send none. Only this event carries `metadata.client`, " +
		"the requester's IP, user agent and origin, and `metadata.visitor`, the visitor an application's " +
		"server named in a sign-in call; other events of the same request join to it through `request_id`."},

	"project.created": {description: "A project was created."},
	"project.updated": {description: "A project was updated. The payload holds the fields that changed, " +
		"with their new values."},
	"project.deleted": {description: "A project was deleted."},
	"project.expired": {description: "Nobody claimed the project within its claim window, and the cell " +
		"that holds it deleted it. The actor type is system. Only a deployment with cells deletes an " +
		"unclaimed project."},

	"user.created": {description: "A user was created. The payload lists the attribute keys written, " +
		"with values only for schema fields marked `x-audit`."},
	"user.create.failed": {description: "A user could not be created because a unique attribute was already taken. " +
		"The payload's `key_name` names the unique constraint that was hit."},
	"user.updated": {description: "A user's attributes were updated. The payload lists the attribute keys " +
		"written, with values only for schema fields marked `x-audit`."},
	"user.deleted": {description: "A user was deleted. Their sessions, refresh grants and personal access " +
		"tokens end with them, each with an `auth.token.revoked` or `session.deleted` whose `reason` is " +
		"`user_deleted`, and each team membership with a `team.membership.updated`."},
	"user.deactivated": {description: "A user was deactivated because the team that owns their lifecycle was " +
		"deactivated. The payload's `reason` says so."},

	"team.created": {description: "A team was created."},
	"team.updated": {description: "A team was updated. The payload holds the fields that changed, " +
		"with their new values."},
	"team.deactivated": {description: "A team was deactivated."},
	"team.membership.updated": {description: "A user was added to a team, or removed from it. " +
		"The payload's `status` is the membership's new state."},
	"authz.delegation.created": {description: "A client was given a user's authority: an identity assertion " +
		"(ID-JAG) from the issuer of an identity provider connection with an `id_jag` block was exchanged for a token for the " +
		"user. The payload names the client, the issuer, the connection and what the token is for."},
	"authz.delegation.revoked": {description: "A delegation ended before it expired, with the token issued under it. " +
		"The payload says why."},

	"auth.token.issued": {description: "A token was issued."},
	"auth.token.revoked": {description: "A token was revoked. Deleting a session revokes its tokens too. " +
		"Those events carry the session's `session_id` and no `entity_id`, and the `reason` `passkey_removed` when a removed passkey ended the session. Setting a person's password " +
		"or removing a passkey ends their personal access tokens: that event carries the person's `user_id`, no `entity_id`, " +
		"and a payload with the `reason`, the `type` and the `count` of tokens that ended. Disconnecting one " +
		"app names it in `client_id`, with the `reason` `app_disconnected`. An app also loses its access when the " +
		"person declines a scope they had granted it, with the `reason` `scopes_declined`, and when it refreshes " +
		"after the project stopped admitting it, with `client_not_admitted`."},

	"session.established": {description: "A session was established, by a sign-in or by exchanging a session."},
	"session.deleted": {description: "A session ended before it expired: it was revoked, through the API or by the removal of a passkey of its user, or its user was deleted. " +
		"The payload's `reason` says which."},
	"session.expired": {description: "A session expired and was reaped by the background sweeper. " +
		"The actor type is system."},

	"flow.signup_challenge.issued":   {description: "A sign-up proof-of-work challenge was issued."},
	"flow.signup_challenge.consumed": {description: "A signup proof was spent before attempting user creation."},
	"auth.attempt.created": {description: "An authentication attempt started. See " +
		"[Sessions and auth attempts](/docs/concepts/sessions-auth-attempts)."},
	"auth.attempt.handed_off": {description: "An authentication attempt was handed off to a session. " +
		"The attempt is complete, and its verified result moves to the session."},
	"auth.check.failed": {description: "A check in an authentication attempt failed, such as a wrong " +
		"password."},
	"auth.check.succeeded": {description: "A check in an authentication attempt succeeded. The event is also sent " +
		"when a factor is recorded without a challenge, as on sign-up."},
	"auth.request.created": {description: "An app started a sign-in at the OAuth authorization endpoint. The " +
		"payload names the app by its `client_id`."},
	"auth.request.exchange.failed": {description: "An app presented an authorization code at the OAuth token endpoint, " +
		"and a check refused it. The code is used up all the same. The payload names the app by its `client_id` " +
		"and says which check refused the code in `reason`."},
	"auth.request.refused": {description: "A sign-in an app started at the OAuth authorization endpoint ended " +
		"without a code: the person declined, or the request could not be answered. The app was sent the " +
		"OAuth error in the payload's `error`; `client_id` names the app."},
	"auth.consent.granted": {description: "A person consented to an app in the login flow, and the answer is " +
		"remembered for the app's next request. The payload lists the scopes granted and declined; " +
		"`client_id` names the app."},

	"auth.sso.authorization.failed": {description: "A sign-in through an identity provider (SSO) failed at the provider. " +
		"It answered with an error, `access_denied` included, or the callback carried no code."},
	"auth.sso.exchange.succeeded": {description: "The code from a sign-in through an identity provider (SSO) was exchanged. " +
		"This is not a sign-in: the identity may still match no user."},
	"auth.sso.exchange.failed": {description: "A sign-in through an identity provider (SSO) failed after its code arrived. " +
		"The token exchange, the ID token or userinfo validation, or the connection's configuration failed."},

	"flowdef.created": {description: "A flow definition was created. A " +
		"[flow definition](/docs/concepts/flows-and-schemas) sets which step of a sign-in renders when, " +
		"and which fields each step collects."},
	"flowdef.updated": {description: "A flow definition was updated.", status: statusRetired},
	"flowdef.deleted": {description: "A flow definition was deleted.", status: statusRetired},

	"schema.created": {description: "A schema was created."},

	"branding.created": {description: "A branding revision was created."},

	"oauth_settings.created": {description: "A project published a new revision of its OAuth settings, " +
		"which say whether its OAuth authorization server answers. A release build publishes one when the " +
		"bundle's `oauth` resource differs from every earlier revision."},

	"policy.created": {description: "A project published the first revision of a policy. " +
		"A policy guards an operation, such as setting a password."},
	"policy.updated": {description: "A project published a new revision of a policy. The " +
		"payload holds the new revision and its settings."},

	"policy.evaluate.denied": {description: "A project's policy refused an operation, such as setting a password " +
		"that is too short. The payload names the policy revision and the rules that failed. The event is written " +
		"separately from the refusal and can be missing for one."},
	"policy.evaluate.allowed": {description: "A project's policy admitted an operation. The event is written when " +
		"the policy decides: the operation can still fail afterwards, and its own event, joined by `request_id`, " +
		"says that it happened. Sent only by a server that records every policy decision; by default only refusals " +
		"are recorded."},

	"release.created": {description: "A release was created. A [release](/docs/concepts/repo-config) is an immutable " +
		"build of the project's configuration, which a deployment makes live."},
	"release.revoked": {description: "A release was revoked."},

	"application.created": {description: "An application was created, through the API or by the release build " +
		"that first declared it."},
	"application.updated": {description: "An application was revised, through the API or by a release build. " +
		"The payload holds the new " +
		"revision, the name when it changed, and the clients the revision added."},
	"application.client_secret.rotated": {description: "A client's secret was replaced: by " +
		"`rotateApplicationClientSecret` (`POST /applications/{application_id}/client_secret/rotate`), or by a retry " +
		"of `publishApplication` (`POST /applications`) with the same `Idempotency-Key`, which replaces the secrets of " +
		"the clients the first request created. The payload holds those clients, the application's newest revision " +
		"and when the secrets they held before stop working; the event's actor is who replaced them."},

	"connection.created": {description: "A connection was created."},
	"connection.updated": {description: "A connection was revised. The payload holds the new " +
		"revision and the fields that changed."},

	"connection.identity_link.created": {description: "A user was created by a sign-in through an identity provider (SSO) " +
		"and linked to the provider account."},

	"connection.identity_link.deleted": {description: "A person unlinked a provider account from their user. " +
		"The payload names the connection and the user, never the provider's subject."},

	"deployment.created": {description: "A release was deployed, or a deployment rolled back. One event " +
		"per deployment, however many targets it has. A deployment makes a release live on a set of origins."},

	"origin.added": {description: "An origin was added to a project. The payload holds its `pattern` " +
		"and its `kind`, `primary` or `preview`."},
	"origin.removed": {description: "An origin was removed from a project. The payload holds its `pattern` " +
		"and its `kind`, `primary` or `preview`."},

	"variable.set": {description: "A variable was given a value, new or replacing one. One event per kind " +
		"written. The value never appears."},
	"variable.removed": {description: "A variable's value was removed. One event per kind removed."},

	"preview.removed": {description: "A preview was removed before its expiry."},

	"role_assignment.created": {description: "A role on a project was assigned to a user or a team."},
	"role_assignment.deleted": {description: "A role assignment on a project was revoked."},

	"invitation.created": {description: "An invitation was created, new or as the replacement of another."},
	"invitation.accepted": {description: "An invitation was accepted. Role assignment events the acceptance writes " +
		"carry this event's `request_id`; there are none when the user already holds an identical active role assignment."},
	"invitation.rejected": {description: "An invitation was declined."},
	"invitation.cancelled": {description: "A pending invitation was cancelled by an administrator, " +
		"or an unaccepted one was deleted by its replacement."},

	"auth.factor.password.set":     {description: "A user's password was set."},
	"auth.factor.passkey.enrolled": {description: "A passkey was enrolled for a user."},
	"auth.factor.passkey.removed":  {description: "A passkey was removed from a user."},
	"auth.factor.passkey.renamed":  {description: "A passkey was renamed by its user."},
	"auth.factor.passkey.enrollment_refused": {description: "An auth attempt refused to enroll a passkey for a " +
		"user, because the user did not complete the checks the enrollment takes in that attempt. No passkey was stored."},

	"claim.challenge_created": {description: "A claim of the project started: a challenge was created that the " +
		"person claiming it answers in the console. The `entity_id` is the challenge's stored hash, and the " +
		"payload says when it expires."},
	"claim.completed": {description: "A claim of the project finished: the challenge completed and the owning " +
		"team's role assignment was written. The `entity_id` is the challenge's stored hash; the payload names the team. " +
		"The role assignment itself is recorded as `role_assignment.created`."},

	"cell.created": {description: "A platform admin added a cell, which is pending until it joins. Recorded in " +
		"the platform project; the join token never appears."},
	"cell.joined": {description: "A cell joined the platform with its one-time join token and its first public " +
		"key, and is active. Recorded in the platform project, with the system as actor."},
	"cell.key_added": {description: "A cell added a newer public key, signed with a key it had; its older keys " +
		"retire at `retire_after`. Recorded in the platform project, with the system as actor."},
}

func main() {
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		fmt.Fprintln(os.Stderr, "Failed to get current file path")
		os.Exit(1)
	}
	generatorDir := filepath.Dir(filename)
	domainEventPath := filepath.Join(generatorDir, "../../../internal/domain/event.go")
	outDir := filepath.Join(generatorDir, "../../openapi/endpoints/events")
	typesDir := filepath.Join(outDir, "types")
	payloadsDir := filepath.Join(outDir, "payloads")
	webhooksDir := filepath.Join(outDir, "webhooks")
	specPath := filepath.Join(generatorDir, "../../openapi/openapi-spec.yaml")

	eventTypes, err := extractEventTypes(domainEventPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "extract event types: %v\n", err)
		os.Exit(1)
	}
	if err := validateMappings(eventTypes, payloadsDir); err != nil {
		fmt.Fprintf(os.Stderr, "payload map: %v\n", err)
		os.Exit(1)
	}
	if err := validateWebhookDocs(eventTypes); err != nil {
		fmt.Fprintf(os.Stderr, "webhook map: %v\n", err)
		os.Exit(1)
	}
	if err := checkSpecWebhooks(specPath, eventTypes); err != nil {
		fmt.Fprintf(os.Stderr, "spec webhooks: %v\n", err)
		os.Exit(1)
	}

	if err := os.MkdirAll(typesDir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "mkdir types: %v\n", err)
		os.Exit(1)
	}

	// Remove previously generated type files so renames/deletes stay clean.
	if err := removeYAMLFiles(typesDir); err != nil {
		fmt.Fprintf(os.Stderr, "read types dir: %v\n", err)
		os.Exit(1)
	}

	sort.Strings(eventTypes)
	for _, et := range eventTypes {
		slug := eventTypeSlug(et)
		title := eventTypeTitle(et)
		payloadFile := payloadByEventType[et]
		content := fmt.Sprintf(`# Code generated by gen_event_schemas; DO NOT EDIT.
title: %s
description: |
  An event of type %s, with the shared event fields and its own payload.
allOf:
  - $ref: ../event-base.yaml
  - type: object
    required:
      - event_type
      - payload
    properties:
      event_type:
        type: string
        const: %s
      payload:
        $ref: ../payloads/%s
`, title, et, et, payloadFile)
		path := filepath.Join(typesDir, slug+".yaml")
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "write %s: %v\n", path, err)
			os.Exit(1)
		}
	}

	if err := writeEventUnion(outDir, eventTypes); err != nil {
		fmt.Fprintf(os.Stderr, "write event.yaml: %v\n", err)
		os.Exit(1)
	}

	if err := writeWebhooks(webhooksDir, eventTypes); err != nil {
		fmt.Fprintf(os.Stderr, "write webhooks: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("✅ Generated %d event type schemas and webhooks in %s\n", len(eventTypes), outDir)
}

func validateMappings(eventTypes []string, payloadsDir string) error {
	known := make(map[string]struct{}, len(eventTypes))
	for _, et := range eventTypes {
		known[et] = struct{}{}
		payloadFile, ok := payloadByEventType[et]
		if !ok {
			return fmt.Errorf("missing payload mapping for event type %q", et)
		}
		if _, err := os.Stat(filepath.Join(payloadsDir, payloadFile)); err != nil {
			return fmt.Errorf("payload file for %q: %w", et, err)
		}
	}
	for et := range payloadByEventType {
		if _, ok := known[et]; !ok {
			return fmt.Errorf("payload map has unknown event type %q (not in domain.EventType constants)", et)
		}
	}
	return nil
}

func validateWebhookDocs(eventTypes []string) error {
	known := make(map[string]struct{}, len(eventTypes))
	for _, et := range eventTypes {
		known[et] = struct{}{}
		doc, ok := webhookByEventType[et]
		if !ok {
			return fmt.Errorf("missing webhook description for event type %q", et)
		}
		if strings.TrimSpace(doc.description) == "" {
			return fmt.Errorf("empty webhook description for event type %q", et)
		}
	}
	for et := range webhookByEventType {
		if _, ok := known[et]; !ok {
			return fmt.Errorf("webhook map has unknown event type %q (not in domain.EventType constants)", et)
		}
	}
	return nil
}

// checkSpecWebhooks reports where the webhooks the spec root lists differ from
// the domain's event types. The root is written by hand, like its paths, so a
// new event type needs its entry there as well as the file generated here.
func checkSpecWebhooks(specPath string, eventTypes []string) error {
	raw, err := os.ReadFile(specPath)
	if err != nil {
		return err
	}
	var spec struct {
		Webhooks map[string]struct {
			Ref string `yaml:"$ref"`
		} `yaml:"webhooks"`
	}
	if err := yaml.Unmarshal(raw, &spec); err != nil {
		return fmt.Errorf("parse %s: %w", specPath, err)
	}

	known := make(map[string]struct{}, len(eventTypes))
	var problems []string
	for _, et := range eventTypes {
		known[et] = struct{}{}
		want := webhookRef(et)
		listed, ok := spec.Webhooks[et]
		switch {
		case !ok:
			problems = append(problems, fmt.Sprintf("missing %s, with $ref: %s", et, want))
		case listed.Ref != want:
			problems = append(problems, fmt.Sprintf("%s has $ref: %s, want %s", et, listed.Ref, want))
		}
	}
	for name := range spec.Webhooks {
		if _, ok := known[name]; !ok {
			problems = append(problems, fmt.Sprintf("%s is not a domain event type", name))
		}
	}
	if len(problems) == 0 {
		return nil
	}
	sort.Strings(problems)
	return fmt.Errorf("%s does not list one webhook per event type:\n  %s",
		specPath, strings.Join(problems, "\n  "))
}

func writeEventUnion(outDir string, eventTypes []string) error {
	var buf bytes.Buffer
	buf.WriteString(`# Code generated by gen_event_schemas; DO NOT EDIT.
# Discriminated wide-event union (ADR 048 / ADR 049).
description: |
  An event of any type. Read event_type to tell which type it is; each type
  carries its own typed payload.
oneOf:
`)
	for _, et := range eventTypes {
		fmt.Fprintf(&buf, "  - $ref: types/%s.yaml\n", eventTypeSlug(et))
	}
	buf.WriteString(`discriminator:
  propertyName: event_type
  mapping:
`)
	for _, et := range eventTypes {
		fmt.Fprintf(&buf, "    %s: types/%s.yaml\n", et, eventTypeSlug(et))
	}
	return os.WriteFile(filepath.Join(outDir, "event.yaml"), buf.Bytes(), 0o644)
}

// writeWebhooks writes one webhook per event type: the request the shipper
// sends a webhook sink to deliver an event of that type.
func writeWebhooks(webhooksDir string, eventTypes []string) error {
	if err := os.MkdirAll(webhooksDir, 0o755); err != nil {
		return err
	}
	// Remove previously generated webhooks so renames/deletes stay clean.
	if err := removeYAMLFiles(webhooksDir); err != nil {
		return err
	}
	for _, et := range eventTypes {
		path := filepath.Join(webhooksDir, webhookFileName(et))
		if err := os.WriteFile(path, []byte(webhookYAML(et, webhookByEventType[et])), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func webhookYAML(et string, doc webhookDoc) string {
	paragraphs := []string{doc.description}
	switch doc.status {
	case statusRetired:
		paragraphs = append(paragraphs, "Retired: nothing sends this event any more. It stays in the API so "+
			"stored events still decode.")
	case statusContracted:
		paragraphs = append(paragraphs, "Not sent yet: the contract is published ahead of the code that "+
			"sends it.")
	}
	paragraphs = append(paragraphs, "The body is the event as `GET /events` returns it.")

	var buf bytes.Buffer
	fmt.Fprintf(&buf, `# Code generated by gen_event_schemas; DO NOT EDIT.
post:
  operationId: %s
  summary: %s
  description: |
`, webhookOperationID(et), et)
	for i, paragraph := range paragraphs {
		if i > 0 {
			buf.WriteString("\n")
		}
		for _, line := range wrapText(paragraph, 72) {
			fmt.Fprintf(&buf, "    %s\n", line)
		}
	}
	fmt.Fprintf(&buf, "  tags:\n    - %s\n", webhookTag)
	if doc.status == statusRetired {
		buf.WriteString("  deprecated: true\n")
	}
	// The shipper sends no credentials and signs nothing.
	fmt.Fprintf(&buf, `  security: []
  requestBody:
    required: true
    content:
      application/json:
        schema:
          $ref: ../types/%s.yaml
  responses:
    '2XX':
      $ref: ../webhook-delivered.yaml
    default:
      $ref: ../webhook-not-delivered.yaml
`, eventTypeSlug(et))
	return buf.String()
}

// webhookRef is the $ref by which the spec root lists an event type's webhook.
func webhookRef(et string) string {
	return "endpoints/events/webhooks/" + webhookFileName(et)
}

func webhookFileName(et string) string {
	return strings.ReplaceAll(et, ".", "-") + ".yaml"
}

// webhookOperationID writes the event type the way the API's operation ids
// are written: auth.attempt.handed_off is authAttemptHandedOff.
func webhookOperationID(et string) string {
	var b strings.Builder
	for i, part := range strings.FieldsFunc(et, func(r rune) bool { return r == '.' || r == '_' }) {
		if i > 0 {
			part = strings.ToUpper(part[:1]) + part[1:]
		}
		b.WriteString(part)
	}
	return b.String()
}

// wrapText breaks s at spaces into lines of at most width bytes, unless a
// single word is longer.
func wrapText(s string, width int) []string {
	var lines []string
	var line strings.Builder
	for word := range strings.FieldsSeq(s) {
		if line.Len() > 0 && line.Len()+1+len(word) > width {
			lines = append(lines, line.String())
			line.Reset()
		}
		if line.Len() > 0 {
			line.WriteByte(' ')
		}
		line.WriteString(word)
	}
	if line.Len() > 0 {
		lines = append(lines, line.String())
	}
	return lines
}

// removeYAMLFiles deletes the YAML files directly in dir.
func removeYAMLFiles(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".yaml") {
			continue
		}
		_ = os.Remove(filepath.Join(dir, e.Name()))
	}
	return nil
}

func extractEventTypes(path string) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		return nil, err
	}
	var out []string
	ast.Inspect(file, func(n ast.Node) bool {
		genDecl, ok := n.(*ast.GenDecl)
		if !ok || genDecl.Tok != token.CONST {
			return true
		}
		for _, spec := range genDecl.Specs {
			valueSpec, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range valueSpec.Names {
				if !strings.HasPrefix(name.Name, "EventType") || name.Name == "EventType" {
					continue
				}
				if i >= len(valueSpec.Values) {
					continue
				}
				lit, ok := valueSpec.Values[i].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					continue
				}
				out = append(out, strings.Trim(lit.Value, `"`))
			}
		}
		return true
	})
	if len(out) == 0 {
		return nil, fmt.Errorf("no EventType constants found in %s", path)
	}
	return out, nil
}

func eventTypeSlug(et string) string {
	return strings.ReplaceAll(et, ".", "-") + "-event"
}

func eventTypeTitle(et string) string {
	parts := strings.Split(et, ".")
	var b strings.Builder
	for _, p := range parts {
		if p == "" {
			continue
		}
		switch p {
		case "api":
			b.WriteString("API")
		case "totp":
			b.WriteString("TOTP")
		default:
			runes := []rune(p)
			runes[0] = unicode.ToUpper(runes[0])
			for i := 1; i < len(runes); i++ {
				if runes[i-1] == '_' {
					runes[i] = unicode.ToUpper(runes[i])
				}
			}
			s := string(runes)
			s = strings.ReplaceAll(s, "_", "")
			b.WriteString(s)
		}
	}
	b.WriteString("Event")
	return b.String()
}
