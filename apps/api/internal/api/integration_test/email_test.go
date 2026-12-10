//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/email"
	"github.com/zitadel/nextgen/internal/email/emailtest"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	api "go.zitadel.com/zitadel/v5/api"
)

// emailFixture is a project the email tests send from, with a client that
// carries its project secret.
type emailFixture struct {
	project *domain.Project
	client  *helpers.ApiClient
}

func newEmailFixture(t *testing.T, claimed bool) emailFixture {
	t.Helper()
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(),
		[]domain.Origin{{Pattern: "https://app.acme.com", Kind: domain.OriginKindPrimary}}, true)
	require.NoError(t, err)
	if claimed {
		claimProject(t, project.ID)
	}
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)
	return emailFixture{project: project, client: client}
}

func (f emailFixture) projectID() api.ProjectID { return api.ProjectID(f.project.ID) }

func (f emailFixture) setSecrets(t *testing.T, values map[string]string) {
	t.Helper()
	body := api.UpdateVariablesRequest{}
	for name, value := range values {
		body[name] = api.NewSecretVariableInputVariableInput(api.SecretVariableInput{
			Value:  api.NewStringVariableScalar(value),
			Secret: true,
		})
	}
	res, err := f.client.SetVariables(t.Context(), body, api.SetVariablesParams{
		ProjectID: f.projectID(),
		Kind:      api.NewOptVariableKind(api.VariableKindPrimary),
	})
	require.NoError(t, err)
	require.IsType(t, &api.VariablesByKind{}, res, helpers.MustMarshal(t, res))
}

func (f emailFixture) applyEmail(t *testing.T, settings api.EmailSettings) api.ApplyLoginConfigRes {
	t.Helper()
	resp, err := f.client.ApplyLoginConfig(t.Context(), &api.ApplyLoginConfigRequest{
		Set: api.NewOptConfigurationBundle(api.ConfigurationBundle{Email: api.NewOptEmailSettings(settings)}),
	}, api.ApplyLoginConfigParams{ProjectID: f.projectID()})
	require.NoError(t, err)
	return resp
}

func (f emailFixture) invite(t *testing.T, address string) api.CreateInvitationProjectMemberResponse {
	t.Helper()
	req := projectMemberInvitation(api.InvitationProjectMemberPayloadRelationEditor, "Jane Doe")
	if address != "" {
		req.Email = api.NewOptString(address)
	}
	resp, err := f.client.CreateInvitation(t.Context(), api.NewCreateInvitationProjectMemberRequestCreateInvitationRequest(req), api.CreateInvitationParams{ProjectID: f.projectID()})
	require.NoError(t, err)
	created, ok := resp.(*api.CreateInvitationResponse)
	require.True(t, ok, helpers.MustMarshal(t, resp))
	member, ok := created.GetCreateInvitationProjectMemberResponse()
	require.True(t, ok)
	return member
}

func (f emailFixture) devInbox(t *testing.T) []api.DevMessage {
	t.Helper()
	resp, err := f.client.ListDevMessages(t.Context(), api.ListDevMessagesParams{ProjectID: f.projectID()})
	require.NoError(t, err)
	page, ok := resp.(*api.ListDevMessagesResponse)
	require.True(t, ok, helpers.MustMarshal(t, resp))
	return page.Messages
}

// emailEvents answers the project's email.sent and email.failed payloads,
// oldest first.
func (f emailFixture) emailEvents(t *testing.T) []emailEvent {
	t.Helper()
	page, err := harness.EnsureServiceDB(t).Statements().ListEvents(t.Context(), &database.ListOptions[domain.EventField]{
		Filter: database.And(
			database.Equal(database.Col(domain.EventFieldProjectID), f.project.ID),
			database.Equal(database.Col(domain.EventFieldEntityType), "email"),
		),
	})
	require.NoError(t, err)
	out := make([]emailEvent, 0, len(page.Items))
	for _, ev := range page.Items {
		var payload map[string]any
		require.NoError(t, json.Unmarshal(ev.Payload, &payload))
		out = append(out, emailEvent{Type: ev.EventType, Payload: payload, Raw: string(ev.Payload)})
	}
	return out
}

type emailEvent struct {
	Type    domain.EventType
	Payload map[string]any
	Raw     string
}

// TestDevInboxUnclaimedProject: an unclaimed project sends nothing; its mail
// lands in the dev inbox, which its project secret reads and no other
// project's does.
func TestDevInboxUnclaimedProject(t *testing.T) {
	t.Parallel()
	f := newEmailFixture(t, false)

	outcome, err := harness.EnsureMailer(t).Send(t.Context(), service.Mail{
		ProjectID: f.project.ID,
		To:        "jane@example.com",
		Template:  email.TemplateEmailVerification,
		Content:   email.Content{Name: "Acme", Code: "482913", Minutes: 10},
	})
	require.NoError(t, err)
	assert.True(t, outcome.DevInbox)

	messages := f.devInbox(t)
	require.Len(t, messages, 1)
	m := messages[0]
	assert.Equal(t, api.DevMessageTemplateEmailVerification, m.Template)
	assert.Equal(t, "jane@example.com", m.To)
	assert.Equal(t, "482913", m.Code.Value)
	assert.Contains(t, m.Text, "482913")
	assert.True(t, strings.HasPrefix(m.ID, "devmsg_"), m.ID)

	events := f.emailEvents(t)
	require.Len(t, events, 1)
	assert.Equal(t, domain.EventTypeEmailSent, events[0].Type)
	assert.Equal(t, "dev_inbox", events[0].Payload["provider"])
	assert.Equal(t, "email_verification", events[0].Payload["template"])
	assert.NotContains(t, events[0].Raw, "482913", "an event never carries the code")
	assert.NotContains(t, events[0].Raw, "jane@example.com", "an event never carries the address")

	t.Run("another project's secret does not read it", func(t *testing.T) {
		other := newEmailFixture(t, false)
		resp, err := other.client.ListDevMessages(t.Context(), api.ListDevMessagesParams{ProjectID: f.projectID()})
		require.NoError(t, err)
		_, ok := resp.(*api.ListDevMessagesResponse)
		assert.False(t, ok, helpers.MustMarshal(t, resp))
		assert.Empty(t, other.devInbox(t))
	})

	t.Run("an unclaimed project with email settings still uses the dev inbox", func(t *testing.T) {
		key := "re_" + strings.ToLower(helpers.ProjectName())
		f.setSecrets(t, map[string]string{"RESEND_KEY": key})
		resp := f.applyEmail(t, api.EmailSettings{
			Provider: api.EmailSettingsProviderResend,
			From:     "Acme <no-reply@acme.test>",
			APIKey:   api.NewOptString("${{ RESEND_KEY }}"),
		})
		require.IsType(t, &api.LoginConfig{}, resp, helpers.MustMarshal(t, resp))

		outcome, err := harness.EnsureMailer(t).Send(t.Context(), service.Mail{
			ProjectID: f.project.ID,
			To:        "jane@example.com",
			Template:  email.TemplatePasswordReset,
			Content:   email.Content{Name: "Acme", Code: "111222", Minutes: 10},
		})
		require.NoError(t, err)
		assert.True(t, outcome.DevInbox)
		assert.Empty(t, helpers.Resend().Messages(key))
		assert.Len(t, f.devInbox(t), 2)
	})
}

// TestInvitationMailThroughResend: a claimed project that names Resend mails
// the invitation link through it, with the key its secret variable holds.
func TestInvitationMailThroughResend(t *testing.T) {
	t.Parallel()
	f := newEmailFixture(t, true)
	resend := api.EmailSettings{
		Provider: api.EmailSettingsProviderResend,
		From:     "Acme <no-reply@acme.test>",
		APIKey:   api.NewOptString("${{ RESEND_KEY }}"),
	}

	t.Run("the change is refused while the key's variable has no value", func(t *testing.T) {
		names := refusedNames(t, f.applyEmail(t, resend), domain.ErrDeploymentVariablesMissing(domain.DeploymentOriginKindPrimary, nil).Code)
		assert.JSONEq(t, `["RESEND_KEY"]`, names)
	})

	key := "re_" + strings.ToLower(helpers.ProjectName())
	f.setSecrets(t, map[string]string{"RESEND_KEY": key})
	applied := f.applyEmail(t, resend)
	require.IsType(t, &api.LoginConfig{}, applied, helpers.MustMarshal(t, applied))
	assert.True(t, domain.PrefixEmailSettings.Matches(helpers.LiveRevision(t, applied.(*api.LoginConfig), api.ReleasePointerKindEmail, domain.ReleaseEmailHandle)))

	t.Run("the login config reads the key back as its reference", func(t *testing.T) {
		raw := helpers.MustMarshal(t, applied)
		assert.NotContains(t, raw, key)
	})

	invitation := f.invite(t, "jane@example.com")
	assert.Equal(t, api.CreateInvitationProjectMemberResponseEmailDeliverySent, invitation.EmailDelivery.Value)

	sent := helpers.Resend().Messages(key)
	require.Len(t, sent, 1)
	assert.Equal(t, "Acme <no-reply@acme.test>", sent[0].From)
	assert.Equal(t, []string{"jane@example.com"}, sent[0].To)
	assert.Contains(t, sent[0].Text, invitation.Link)
	assert.Contains(t, sent[0].HTML, "href=")
	assert.Empty(t, f.devInbox(t), "a claimed project with a provider sends nothing to the dev inbox")

	events := f.emailEvents(t)
	require.Len(t, events, 1)
	assert.Equal(t, domain.EventTypeEmailSent, events[0].Type)
	assert.Equal(t, "resend", events[0].Payload["provider"])
	assert.Equal(t, "invitation", events[0].Payload["template"])
	assert.NotContains(t, events[0].Raw, "jane@example.com")

	t.Run("a refusal fails the mail, not the invitation", func(t *testing.T) {
		g := newEmailFixture(t, true)
		g.setSecrets(t, map[string]string{"RESEND_KEY": "refuse_" + strings.ToLower(helpers.ProjectName())})
		require.IsType(t, &api.LoginConfig{}, g.applyEmail(t, resend))

		invitation := g.invite(t, "jane@example.com")
		assert.Equal(t, api.CreateInvitationProjectMemberResponseEmailDeliveryFailed, invitation.EmailDelivery.Value)
		assert.NotEmpty(t, invitation.Link)

		events := g.emailEvents(t)
		require.Len(t, events, 1)
		assert.Equal(t, domain.EventTypeEmailFailed, events[0].Type)
		assert.Equal(t, "provider_refused", events[0].Payload["reason"])
		assert.EqualValues(t, 403, events[0].Payload["status"])
	})
}

// TestInvitationMailThroughSMTP: a claimed project that names an SMTP server
// signs in there with the credentials its secret variables hold.
func TestInvitationMailThroughSMTP(t *testing.T) {
	t.Parallel()
	f := newEmailFixture(t, true)
	server := emailtest.NewSMTPServer(t)

	f.setSecrets(t, map[string]string{"SMTP_USER": "mailer", "SMTP_PASSWORD": "pa55word"})
	applied := f.applyEmail(t, api.EmailSettings{
		Provider: api.EmailSettingsProviderSMTP,
		From:     "no-reply@acme.test",
		SMTP: api.NewOptEmailSettingsSMTP(api.EmailSettingsSMTP{
			Host:     server.Host,
			Port:     server.Port,
			Username: api.NewOptString("${{ SMTP_USER }}"),
			Password: api.NewOptString("${{ SMTP_PASSWORD }}"),
		}),
	})
	require.IsType(t, &api.LoginConfig{}, applied, helpers.MustMarshal(t, applied))

	invitation := f.invite(t, "jane@example.com")
	assert.Equal(t, api.CreateInvitationProjectMemberResponseEmailDeliverySent, invitation.EmailDelivery.Value)

	received := server.Messages()
	require.Len(t, received, 1)
	assert.Equal(t, "mailer:pa55word", received[0].Auth)
	assert.Equal(t, "no-reply@acme.test", received[0].From)
	assert.Equal(t, []string{"jane@example.com"}, received[0].To)
	assert.Contains(t, received[0].Raw, "multipart/alternative")

	events := f.emailEvents(t)
	require.Len(t, events, 1)
	assert.Equal(t, domain.EventTypeEmailSent, events[0].Type)
	assert.Equal(t, "smtp", events[0].Payload["provider"])
	assert.NotContains(t, events[0].Raw, strconv.Itoa(server.Port))
}

// TestInvitationMailClaimedWithoutProvider: a claimed project that names no
// provider keeps using the dev inbox, and says so.
func TestInvitationMailClaimedWithoutProvider(t *testing.T) {
	t.Parallel()
	f := newEmailFixture(t, true)

	invitation := f.invite(t, "jane@example.com")
	assert.Equal(t, api.CreateInvitationProjectMemberResponseEmailDeliveryDevInbox, invitation.EmailDelivery.Value)

	messages := f.devInbox(t)
	require.Len(t, messages, 1)
	assert.Equal(t, api.DevMessageTemplateInvitation, messages[0].Template)
	assert.Equal(t, invitation.Link, messages[0].Link.Value)

	t.Run("no email named, no mail", func(t *testing.T) {
		invitation := f.invite(t, "")
		assert.False(t, invitation.EmailDelivery.IsSet())
	})
}
