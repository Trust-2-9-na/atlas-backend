package utils

import (
	"bytes"
	"html/template"
)

type EmailTemplateData struct {
	AppName    string
	Title      string
	Body       string
	ActionURL  string
	ActionText string
}

const baseEmailTemplate = `
<!doctype html>
<html>
  <body style="font-family: Arial, sans-serif; color: #111827; line-height: 1.5;">
    <div style="max-width: 640px; margin: 0 auto; padding: 24px;">
      <h2>{{.Title}}</h2>
      <p>{{.Body}}</p>
      {{if .ActionURL}}
      <p>
        <a href="{{.ActionURL}}" style="display: inline-block; padding: 10px 16px; background: #2563eb; color: #ffffff; text-decoration: none; border-radius: 6px;">
          {{.ActionText}}
        </a>
      </p>
      {{end}}
      <p style="font-size: 12px; color: #6b7280;">Sent by {{.AppName}}</p>
    </div>
  </body>
</html>`

func RenderEmailTemplate(data EmailTemplateData) (string, error) {
	if data.AppName == "" {
		data.AppName = "Atlas ERP"
	}
	if data.ActionText == "" {
		data.ActionText = "Open"
	}

	tmpl, err := template.New("email").Parse(baseEmailTemplate)
	if err != nil {
		return "", err
	}

	var body bytes.Buffer
	if err := tmpl.Execute(&body, data); err != nil {
		return "", err
	}

	return body.String(), nil
}

func RenderInviteEmail(appName, inviteURL string) (string, error) {
	return RenderEmailTemplate(EmailTemplateData{
		AppName:    appName,
		Title:      "You have been invited to Atlas ERP",
		Body:       "An administrator has created an account for you. Use the button below to activate your account and set your password.",
		ActionURL:  inviteURL,
		ActionText: "Accept invite",
	})
}
