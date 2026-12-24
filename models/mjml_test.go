package models

import (
	"html/template"
	"os"
	"strings"
	"testing"
)

type mjmlLocale struct{}

func (mjmlLocale) T(key string) string { return key }

func TestMJMLCampaign(t *testing.T) {
	sample, err := os.ReadFile("../static/email-templates/sample-mjml.tpl")
	if err != nil {
		t.Fatal(err)
	}
	funcs := template.FuncMap{
		"L":              func() mjmlLocale { return mjmlLocale{} },
		"UnsubscribeURL": func(any) string { return "https://example.org/unsubscribe" },
		"MessageURL":     func(any) string { return "https://example.org/message" },
		"TrackView":      func(any) string { return "view-pixel" },
		"TrackLink":      func(url string, _ any) string { return url + "/tracked" },
	}
	const fragment = `<mj-text>Hello {{ .Name }}</mj-text><mj-button href="https://example.org@TrackLink">Visit</mj-button><mj-button href="{{ TrackLink "https://example.net" }}">More</mj-button>`
	const doc = `<mjml><mj-body><mj-section><mj-column>` + fragment + `</mj-column></mj-section></mj-body></mjml>`
	for _, tt := range []struct{ name, base, body, want string }{
		{"sample", string(sample), fragment, "view-pixel"},
		{"standalone", `{{ template "content" . }}`, doc, "<html"},
		{"archive", `<main>{{template "content" .}}</main>`, fragment, "<main>"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := Campaign{ContentType: CampaignContentTypeMJML, TemplateBody: tt.base, Body: tt.body, Subject: "News"}
			if err := c.CompileTemplate(funcs); err != nil {
				t.Fatal(err)
			}
			var out strings.Builder
			if err := c.Tpl.ExecuteTemplate(&out, BaseTpl, map[string]any{"Name": "Ada", "Campaign": c}); err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{tt.want, "Hello Ada", "https://example.org/tracked", "https://example.net/tracked"} {
				if !strings.Contains(out.String(), want) {
					t.Errorf("missing %q in %s", want, out.String())
				}
			}
		})
	}
}

func TestMJMLDraft(t *testing.T) {
	c := Campaign{ContentType: CampaignContentTypeMJML, Body: " "}
	if err := c.CompileTemplate(nil); err != nil {
		t.Fatal(err)
	}
	c.Subject = "{{ invalid }}"
	if err := c.CompileTemplate(nil); err == nil {
		t.Fatal("accepted invalid draft subject")
	}
	c.Subject = ""
	c.Headers = []map[string]string{{"X-Test": "{{ invalid }}"}}
	if err := c.CompileTemplate(nil); err == nil {
		t.Fatal("accepted invalid draft header")
	}
	c.Headers = nil
	c.Body = "<mjml><mj-body>"
	if err := c.CompileTemplate(nil); err == nil {
		t.Fatal("accepted malformed MJML")
	}
}

func TestMJMLConversion(t *testing.T) {
	for _, tt := range []struct{ from, body, want string }{
		{"markdown", "**Hello**", "<strong>Hello</strong>"},
		{"plain", "Hello\nworld", "world"},
		{"html", "<b>Hello</b>", "<b>Hello</b>"},
	} {
		c := Campaign{Body: tt.body}
		body, err := c.ConvertContent(tt.from, "mjml")
		if err != nil {
			t.Fatal(err)
		}
		c.Body = body
		out, err := c.ConvertContent("mjml", "html")
		if err != nil || !strings.Contains(out, tt.want) {
			t.Errorf("%s conversion: %q, %v", tt.from, out, err)
		}
	}
}
