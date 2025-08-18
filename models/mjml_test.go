package models

import (
	"html/template"
	"os"
	"strings"
	"testing"

	"gopkg.in/volatiletech/null.v6"
)

var mjmlFuncs = template.FuncMap{
	"Safe":      func(s string) template.HTML { return template.HTML(s) },
	"TrackView": func(data any) template.HTML { return "Pixel" },
	"TrackLink": func(url string, data any) string { return url + "?tracked" },
}

// mjmlRender compiles a campaign and executes it with the given data.
func mjmlRender(t *testing.T, c Campaign, data any) string {
	t.Helper()
	if err := c.CompileTemplate(mjmlFuncs); err != nil {
		t.Fatal(err)
	}

	var b strings.Builder
	if err := c.Tpl.ExecuteTemplate(&b, BaseTpl, data); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestMJMLCampaign(t *testing.T) {
	const (
		layout  = `<mjml><mj-head><mj-attributes><mj-text color="#123456" /></mj-attributes></mj-head><mj-body>{{ template "content" . }}<mj-section><mj-column><mj-text>Footer{{ TrackView }}</mj-text></mj-column></mj-section></mj-body></mjml>`
		section = `<mj-section><mj-column><mj-text>Hi {{ . }}</mj-text><mj-button href="{{ TrackLink "https://example.org/?a=b&c=d" }}">Open</mj-button></mj-column></mj-section>`
		doc     = `<mjml lang="en"><mj-body>` + section + `</mj-body></mjml>`
	)

	// Only the MJML layout is a selected template. Others are bodies of the template None.
	f := func(tpl, body string, want ...string) {
		t.Helper()
		out := mjmlRender(t, Campaign{ContentType: CampaignContentTypeMJML, TemplateID: null.NewInt(1, tpl == layout), TemplateBody: tpl, Body: body}, "<A&B>")
		for _, w := range append(want, "Hi &lt;A&amp;B&gt;", `href="https://example.org/?a=b&amp;c=d?tracked"`) {
			if !strings.Contains(out, w) {
				t.Errorf("%q in %q: missing %q", body, tpl, w)
			}
		}
		if strings.Contains(out, "<mj-") || strings.Count(out, "<html") != 1 {
			t.Errorf("%q in %q: invalid or unrendered document", body, tpl)
		}
		// Outlook's conditional comments must survive html/template intact.
		if n := strings.Count(out, "<!--[if"); n == 0 || n != strings.Count(out, "<![endif]-->") || strings.Contains(out, "&lt;!") {
			t.Errorf("%q in %q: broken Outlook conditional comments", body, tpl)
		}
	}

	f(layout, section, "#123456", "Footer", "Pixel")
	f(layout, strings.Replace(section, "Hi", "&lt;b&gt;literal&lt;/b&gt; Hi", 1), "&lt;b&gt;literal&lt;/b&gt;")
	f(layout, "<!-- Intro -->"+section, "Footer")
	f(layout, "<mj-raw>{{ if . }}</mj-raw>"+section+"<mj-raw>{{ end }}</mj-raw>", "Footer")
	f("", doc, `lang="en"`)
	f("", "<!-- intro -->\n"+doc, `lang="en"`)
	f("<html>"+ContentTag+"</html>", doc, `lang="en"`)
}

func TestMJMLBaseTemplate(t *testing.T) {
	const layout = `<mjml><mj-body><mj-section><mj-column><mj-text>Header</mj-text></mj-column></mj-section>{{ template "content" . }}</mj-body></mjml>`
	f := func(typ, body string) {
		t.Helper()
		out := mjmlRender(t, Campaign{ContentType: typ, TemplateBody: layout, Body: body}, "A&B")
		if !strings.Contains(out, "Header") || strings.Count(out, "<strong>A&amp;B</strong>") != 1 || strings.Contains(out, "<mj-") {
			t.Errorf("%s: unexpected output: %s", typ, out)
		}
	}

	f(CampaignContentTypeHTML, "<strong>{{ . }}</strong>")
	f(CampaignContentTypeRichtext, "<p><strong>{{ . }}</strong></p>")
	f(CampaignContentTypeMarkdown, "**{{ . }}**")
}

func TestMJMLErrors(t *testing.T) {
	const layout = `<mjml><mj-body>{{ template "content" . }}</mj-body></mjml>`

	// An empty want expects no error.
	f := func(typ, tpl, body, want string) {
		t.Helper()
		c := Campaign{ContentType: typ, TemplateID: null.NewInt(1, tpl != ""), TemplateBody: tpl, Body: body}
		err := c.CompileTemplate(mjmlFuncs)
		if want == "" {
			if err != nil {
				t.Errorf("%q in %q: %v", body, tpl, err)
			}
			return
		}
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q in %q: expected %q, got %v", body, tpl, want, err)
		}
	}

	const mj = CampaignContentTypeMJML
	f(mj, "", "<mj-section />", "complete <mjml> document")
	f(mj, ContentTag, "<mj-section />", "requires an MJML template or the template None")
	f(mj, layout, "<mjml><mj-body /></mjml>", "select the template None")
	f(mj, layout, "{{ if . }}<mj-section />{{ end }}", "<mj-raw>")
	f(mj, layout, "Hello", "<mj-raw>")
	f(mj, layout, "<mj-text>Hello</mj-text>", "not allowed inside <mj-body>")
	f(mj, layout, "<mj-section><mj-column><mj-buton>Go</mj-buton></mj-column></mj-section>", "unknown component")
	f(mj, `<mjml><mj-body><mj-section><mj-column>{{ template "content" . }}</mj-column></mj-section></mj-body></mjml>`, "<mj-section><mj-column><mj-text>x</mj-text></mj-column></mj-section>", "not allowed inside <mj-column>")
	f(mj, "", "<mjml><mj-body /></mjml><mjml><mj-body /></mjml>", "single <mjml> document")
	f(mj, "", "<mjml><mj-body><mj-section /></mj-body><mj-body /></mjml>", "single <mj-body>")
	f(mj, "", "<mjml><mj-body /><mj-section /></mjml>", "not allowed outside <mj-body>")
	f(mj, layout, "<mj-section><mj-column><mj-text>Unclosed</mj-column></mj-section><mj-section><mj-column><mj-text>x</mj-text></mj-column></mj-section>", "Check that it's closed")
	f(mj, layout, "<mj-section><mj-column><mj-text>x</mj-column></mj-section>", "error compiling MJML")
	f(mj, "", "<mjml><mj-head /></mjml>", "single <mj-body>")
	f("plain", layout, "Hi", "cannot use MJML templates")

	// Empty drafts are allowed.
	f(mj, "", "", "")
	f(mj, layout, "", "")
}

func TestMJMLConvert(t *testing.T) {
	c := Campaign{Body: `<mj-section><mj-column><mj-text>Hello {{ .Name }}</mj-text><mj-button href="{{ TrackLink "https://example.org" . }}">Go</mj-button></mj-column></mj-section>`}
	out, err := c.ConvertContent(CampaignContentTypeMJML, CampaignContentTypeHTML)
	if err != nil || !strings.Contains(out, "Hello {{ .Name }}") || !strings.Contains(out, `href="https://example.org@TrackLink"`) {
		t.Errorf("unexpected conversion: %v: %s", err, out)
	}
}

func TestMJMLTemplate(t *testing.T) {
	f := func(body string, ok bool) {
		t.Helper()
		if err := validateMJMLTemplate(body); (err == nil) != ok {
			t.Errorf("%s: ok=%v, got %v", body, ok, err)
		}
	}

	b, err := os.ReadFile("../static/email-templates/sample-mjml.tpl")
	if err != nil {
		t.Fatal(err)
	}
	f(string(b), true)
	f(`<mjml><mj-body>{{ template "content" . }}{{ template "content" . }}</mj-body></mjml>`, false)
	f(`<mjml><mj-body><!-- {{ template "content" . }} --></mj-body></mjml>`, false)
	f(`<mjml><mj-body><mj-raw>{{ template "content" . }}</mj-raw></mj-body></mjml>`, false)
	f(`<mjml><mj-body><mj-section><mj-column>{{ template "content" . }}</mj-column></mj-section></mj-body></mjml>`, false)
}
