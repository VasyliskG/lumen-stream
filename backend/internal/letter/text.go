package letter

import (
	"bytes"
	"fmt"
	"html/template"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"strings"
	"time"

	"github.com/google/uuid"
)

// text is a letter in both languages at once. The language of the interface is known
// only to the browser, and a stranger may ask for a reset or sign in, so their
// language must not decide what the owner reads.
type text struct {
	Subject string
	Link    string
	Parts   []part
}

type part struct {
	Language string
	Title    string
	Lines    []string
	// Button is the name of the link.
	Button string
	After  string
}

// textOf writes the letter. The name of the user is not in it: anyone can register a
// foreign address, and the name would carry their words to its owner.
func textOf(kind Kind, site, key, deviceName string) text {
	// The key stands after "#": browsers send this part neither to the server nor in
	// Referer, so it does not get into any log.
	switch kind {
	case KindConfirmEmail:
		return text{
			Subject: "Підтвердьте пошту / Confirm your email",
			Link:    site + "/confirm-email#" + key,
			Parts: []part{{
				Language: "uk", Title: "Підтвердьте пошту",
				Lines:  []string{"Цю адресу вказали під час реєстрації на lumen-stream. Підтвердьте її, щоб коментувати й завантажувати відео."},
				Button: "Підтвердити пошту",
				After:  "Посилання діє 24 години й лише один раз. Якщо ви не реєструвалися, нічого не робіть.",
			}, {
				Language: "en", Title: "Confirm your email",
				Lines:  []string{"This address was used to sign up for lumen-stream. Confirm it to comment and upload videos."},
				Button: "Confirm email",
				After:  "The link works for 24 hours and only once. If you did not sign up, do nothing.",
			}},
		}
	case KindResetPassword:
		return text{
			Subject: "Новий пароль / Reset your password",
			Link:    site + "/reset-password#" + key,
			Parts: []part{{
				Language: "uk", Title: "Новий пароль",
				Lines:  []string{"Хтось попросив скинути пароль вашого акаунта на lumen-stream. Якщо це ви, створіть новий пароль."},
				Button: "Створити новий пароль",
				After:  "Посилання діє 1 годину й лише один раз. Якщо це не ви, нічого не робіть: пароль не зміниться.",
			}, {
				Language: "en", Title: "Reset your password",
				Lines:  []string{"Somebody asked to reset the password of your lumen-stream account. If it was you, create a new password."},
				Button: "Create a new password",
				After:  "The link works for 1 hour and only once. If it was not you, do nothing: the password stays the same.",
			}},
		}
	case KindPasswordChanged:
		return text{
			Subject: "Пароль змінено / Your password was changed",
			Link:    site + "/forgot-password",
			Parts: []part{{
				Language: "uk", Title: "Пароль змінено",
				Lines:  []string{"Пароль вашого акаунта на lumen-stream щойно змінили, а інші сеанси завершили."},
				Button: "Скинути пароль",
				After:  "Якщо це були ви, нічого не робіть. Якщо ні, скиньте пароль.",
			}, {
				Language: "en", Title: "Your password was changed",
				Lines:  []string{"The password of your lumen-stream account has just been changed, and the other sessions have ended."},
				Button: "Reset the password",
				After:  "If it was you, do nothing. If not, reset the password.",
			}},
		}
	default: // KindNewDevice
		ukrainian, english := "Невідомий пристрій", "Unknown device"
		if deviceName != "" {
			ukrainian, english = deviceName, deviceName
		}
		return text{
			Subject: "Вхід із нового пристрою / Sign-in from a new device",
			Link:    site + "/settings",
			Parts: []part{{
				Language: "uk", Title: "Вхід із нового пристрою",
				Lines:  []string{"У ваш акаунт на lumen-stream увійшли з нового пристрою:", ukrainian},
				Button: "Переглянути сеанси",
				After:  "Якщо це були ви, нічого не робіть. Якщо ні, змініть пароль: усі інші сеанси завершаться.",
			}, {
				Language: "en", Title: "Sign-in from a new device",
				Lines:  []string{"Somebody signed in to your lumen-stream account from a new device:", english},
				Button: "See the sessions",
				After:  "If it was you, do nothing. If not, change the password: all the other sessions will end.",
			}},
		}
	}
}

func (t text) plain() string {
	var b strings.Builder
	for i, p := range t.Parts {
		if i > 0 {
			b.WriteString("\n----\n\n")
		}
		fmt.Fprintf(&b, "%s\n\n%s\n\n%s:\n%s\n\n%s\n", p.Title, strings.Join(p.Lines, "\n"), p.Button, t.Link, p.After)
	}
	return b.String()
}

// Mail programs ignore style sheets, so the styles stand in the elements.
var page = template.Must(template.New("letter").Parse(`<!doctype html>
<html lang="uk">
<head><meta charset="utf-8"><meta name="referrer" content="no-referrer"><title>{{.Subject}}</title></head>
<body style="margin:0;padding:24px;background:#eef0f8;color:#1e2446;font:16px/1.5 sans-serif">
{{range .Parts}}<div lang="{{.Language}}" style="max-width:480px;margin:0 auto 24px;padding:24px;background:#ffffff">
<h1 style="margin:0 0 16px;font-size:22px">{{.Title}}</h1>
{{range .Lines}}<p>{{.}}</p>
{{end}}<p><a href="{{$.Link}}" rel="noreferrer" style="display:inline-block;padding:12px 20px;background:#1e2446;color:#ffffff;text-decoration:none">{{.Button}}</a></p>
<p>{{.After}}</p>
</div>
{{end}}</body>
</html>
`))

// compose builds the message. The same letter always has the same Message-ID, so if
// it goes twice after a failure, mail programs can see that it is one letter.
func compose(from mail.Address, to string, id uuid.UUID, t text) ([]byte, error) {
	var html bytes.Buffer
	if err := page.Execute(&html, t); err != nil {
		return nil, fmt.Errorf("write letter: %w", err)
	}
	var body bytes.Buffer
	parts := multipart.NewWriter(&body)
	for _, version := range []struct{ mediaType, content string }{
		{"text/plain", t.plain()}, {"text/html", html.String()},
	} {
		w, err := parts.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {version.mediaType + "; charset=utf-8"},
			"Content-Transfer-Encoding": {"quoted-printable"},
		})
		if err != nil {
			return nil, fmt.Errorf("write letter: %w", err)
		}
		encoder := quotedprintable.NewWriter(w)
		if _, err := encoder.Write([]byte(version.content)); err != nil {
			return nil, fmt.Errorf("write letter: %w", err)
		}
		if err := encoder.Close(); err != nil {
			return nil, fmt.Errorf("write letter: %w", err)
		}
	}
	if err := parts.Close(); err != nil {
		return nil, fmt.Errorf("write letter: %w", err)
	}

	_, domain, _ := strings.Cut(from.Address, "@")
	recipient := mail.Address{Address: to}
	var message bytes.Buffer
	for _, header := range [][2]string{
		{"From", from.String()},
		{"To", recipient.String()},
		{"Subject", mime.BEncoding.Encode("utf-8", t.Subject)},
		{"Date", time.Now().Format(time.RFC1123Z)},
		{"Message-ID", "<" + id.String() + "@" + domain + ">"},
		{"Auto-Submitted", "auto-generated"},
		{"MIME-Version", "1.0"},
		{"Content-Type", `multipart/alternative; boundary="` + parts.Boundary() + `"`},
	} {
		message.WriteString(header[0] + ": " + header[1] + "\r\n")
	}
	message.WriteString("\r\n")
	message.Write(body.Bytes())
	return message.Bytes(), nil
}
