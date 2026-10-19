package transactionalemail

import (
	"bytes"
	"fmt"
	htmltmpl "html/template"
	"io"
	"strings"
	texttmpl "text/template"
)

func validData(name string, data Data) bool {
	switch name {
	case TemplatePasswordReset, TemplateEmailVerify:
		return strings.TrimSpace(data["url"]) != ""
	case TemplateWorkspaceInvite:
		return strings.TrimSpace(data["url"]) != "" && strings.TrimSpace(data["workspace"]) != "" && strings.TrimSpace(data["role"]) != ""
	case TemplateSLAAlert:
		return strings.TrimSpace(data["conversation"]) != "" && strings.TrimSpace(data["workspace"]) != ""
	case TemplateDailyDigest:
		return strings.TrimSpace(data["workspace"]) != "" && strings.TrimSpace(data["summary"]) != ""
	case TemplateWebsiteConversation:
		return strings.TrimSpace(data["transcript"]) != ""
	case TemplateWebsiteReply:
		return strings.TrimSpace(data["reply"]) != ""
	default:
		return false
	}
}

type templateDef struct{ subject, text, html string }

var templates = map[string]templateDef{
	TemplatePasswordReset:       {"Reset your Inquiry password", "Use this link to reset your password: {{.url}}\nIf you did not request this, ignore this message.", `<p>Use this link to reset your password:</p><p><a href="{{.url}}">Reset password</a></p><p>If you did not request this, ignore this message.</p>`},
	TemplateEmailVerify:         {"Verify your Inquiry email", "Verify your email address: {{.url}}", `<p>Verify your email address:</p><p><a href="{{.url}}">Verify email</a></p>`},
	TemplateWorkspaceInvite:     {"You're invited to {{.workspace}} on Inquiry", "You have been invited to {{.workspace}} as {{.role}}. Join here: {{.url}}", `<p>You have been invited to <strong>{{.workspace}}</strong> as {{.role}}.</p><p><a href="{{.url}}">Join workspace</a></p>`},
	TemplateSLAAlert:            {"A conversation needs attention", "{{.conversation}} in {{.workspace}} has passed its response target.", `<p><strong>{{.conversation}}</strong> in {{.workspace}} has passed its response target.</p>`},
	TemplateDailyDigest:         {"Your Inquiry daily digest for {{.workspace}}", "{{.summary}}", `<p>{{.summary}}</p>`},
	TemplateWebsiteConversation: {"Your conversation", "Here is your conversation with {{.site}}:\n\n{{.transcript}}\n\nTo continue, open the website where you started this chat.", `<p>Here is your conversation with {{.site}}:</p><pre>{{.transcript}}</pre><p>To continue, open the website where you started this chat.</p>`},
	TemplateWebsiteReply:        {"A reply to your website conversation", "{{.reply}}\n\nTo continue, open the website where you started this chat.", `<p>{{.reply}}</p><p>To continue, open the website where you started this chat.</p>`},
}

func Render(id, recipient, name string, data Data) (Rendered, error) {
	t, ok := templates[name]
	if !ok || !validAddress(recipient) || !validData(name, data) {
		return Rendered{}, ErrInvalidEmail
	}
	var out Rendered
	out.ID, out.To = id, recipient
	for _, part := range []struct {
		source string
		dst    *string
		html   bool
	}{{t.subject, &out.Subject, false}, {t.text, &out.Text, false}, {t.html, &out.HTML, true}} {
		var parsed interface{ Execute(io.Writer, any) error }
		var err error
		if part.html {
			parsed, err = htmltmpl.New(name).Parse(part.source)
		} else {
			parsed, err = texttmpl.New(name).Parse(part.source)
		}
		if err != nil {
			return Rendered{}, fmt.Errorf("transactional email: parse template: %w", err)
		}
		var b bytes.Buffer
		if err := parsed.Execute(&b, data); err != nil {
			return Rendered{}, fmt.Errorf("transactional email: render template: %w", err)
		}
		value := b.String()
		if part.dst == &out.Subject {
			value = strings.NewReplacer("\r", " ", "\n", " ").Replace(value)
		}
		*part.dst = value
	}
	return out, nil
}
