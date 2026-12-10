package email

import (
	"bytes"
	"fmt"
	htmltemplate "html/template"
	texttemplate "text/template"
)

// Template names a kind of message. Its value is what the email.sent and
// email.failed events and the dev inbox record.
type Template string

const (
	// TemplateEmailVerification carries a code that verifies the address.
	TemplateEmailVerification Template = "email_verification"
	// TemplatePasswordReset carries a code that lets the user set a new
	// password.
	TemplatePasswordReset Template = "password_reset"
	// TemplateInvitation carries the link that accepts an invitation.
	TemplateInvitation Template = "invitation"
)

// Content is what a template is rendered with. A template reads the fields
// it needs: a code template Code and Minutes, the invitation Link and
// Inviter.
type Content struct {
	// Name is who the message comes from in its text: the project, or the
	// sender's display name.
	Name    string
	Code    string
	Minutes int
	Link    string
	Inviter string
}

type template struct {
	subject string
	text    *texttemplate.Template
	html    *htmltemplate.Template
}

func newTemplate(subject, text, html string) template {
	return template{
		subject: subject,
		text:    texttemplate.Must(texttemplate.New("text").Parse(text)),
		html:    htmltemplate.Must(htmltemplate.New("html").Parse(htmlFrame(html))),
	}
}

func htmlFrame(body string) string {
	return `<!doctype html><html><body style="font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Helvetica,Arial,sans-serif;color:#111;line-height:1.5">` +
		body + `</body></html>`
}

var templates = map[Template]template{
	TemplateEmailVerification: newTemplate(
		"{{.Code}} is your verification code",
		"Your code to verify your email address for {{.Name}} is:\n\n{{.Code}}\n\nIt expires in {{.Minutes}} minutes. If you did not sign up, ignore this message.\n",
		`<p>Your code to verify your email address for {{.Name}} is:</p><p style="font-size:28px;font-weight:600;letter-spacing:4px">{{.Code}}</p><p>It expires in {{.Minutes}} minutes. If you did not sign up, ignore this message.</p>`,
	),
	TemplatePasswordReset: newTemplate(
		"{{.Code}} is your code to reset your password",
		"Your code to reset your password for {{.Name}} is:\n\n{{.Code}}\n\nIt expires in {{.Minutes}} minutes. If you did not ask to reset your password, ignore this message: your password stays as it is.\n",
		`<p>Your code to reset your password for {{.Name}} is:</p><p style="font-size:28px;font-weight:600;letter-spacing:4px">{{.Code}}</p><p>It expires in {{.Minutes}} minutes. If you did not ask to reset your password, ignore this message: your password stays as it is.</p>`,
	),
	TemplateInvitation: newTemplate(
		"You are invited to {{.Name}}",
		"{{if .Inviter}}{{.Inviter}} invited you{{else}}You are invited{{end}} to {{.Name}}.\n\nAccept the invitation:\n{{.Link}}\n",
		`<p>{{if .Inviter}}{{.Inviter}} invited you{{else}}You are invited{{end}} to {{.Name}}.</p><p><a href="{{.Link}}">Accept the invitation</a></p><p style="color:#555;font-size:13px">Or open this link: {{.Link}}</p>`,
	),
}

// Render builds the subject and bodies of a template. The subject is plain
// text; a line break in Content cannot reach a header because Message
// refuses it.
func Render(name Template, content Content) (subject, text, html string, err error) {
	t, ok := templates[name]
	if !ok {
		return "", "", "", fmt.Errorf("email: unknown template %q", name)
	}
	subjectTemplate, err := texttemplate.New("subject").Parse(t.subject)
	if err != nil {
		return "", "", "", err
	}
	var s, tx, h bytes.Buffer
	if err := subjectTemplate.Execute(&s, content); err != nil {
		return "", "", "", err
	}
	if err := t.text.Execute(&tx, content); err != nil {
		return "", "", "", err
	}
	if err := t.html.Execute(&h, content); err != nil {
		return "", "", "", err
	}
	return s.String(), tx.String(), h.String(), nil
}
