package models

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/preslavrachev/gomjml/mjml"
)

var mjmlAction = regexp.MustCompile(`(?s){{.*?}}`)

// Compile MJML templates and their content as a single document. Ordinary
// HTML templates (including archive templates) wrap the rendered fragment.
func compileMJML(base, content string) (string, error) {
	if strings.TrimSpace(content) == "" {
		return "", nil // Empty draft.
	}
	if strings.Contains(base, "<mjml") {
		return renderMJML(RegexpTplTag.ReplaceAllLiteralString(base, content))
	}
	html, err := renderMJMLFragment(content)
	if err != nil || strings.HasPrefix(strings.TrimSpace(content), "<mjml") {
		return html, err
	}
	return RegexpTplTag.ReplaceAllLiteralString(base, html), nil
}

// gomjml only renders all siblings when given a complete document.
// Return just the body contents for fragments embedded in an HTML template.
func renderMJMLFragment(content string) (string, error) {
	s := strings.TrimSpace(content)
	switch {
	case s == "":
		return "", nil
	case strings.HasPrefix(s, "<mjml"):
		return renderMJML(content)
	case strings.HasPrefix(s, "<mj-section"), strings.HasPrefix(s, "<mj-wrapper"):
	case strings.HasPrefix(s, "<mj-column"), strings.HasPrefix(s, "<mj-group"):
		content = "<mj-section>" + content + "</mj-section>"
	default:
		content = "<mj-section><mj-column>" + content + "</mj-column></mj-section>"
	}
	out, err := renderMJML("<mjml><mj-body>" + content + "</mj-body></mjml>")
	if err != nil {
		return "", err
	}
	_, body, ok := strings.Cut(out, "<body")
	_, body, start := strings.Cut(body, ">")
	end := strings.LastIndex(body, "</body>")
	if !ok || !start || end < 0 {
		return "", fmt.Errorf("missing body in rendered MJML")
	}
	return body[:end], nil
}

// Keep Go actions opaque to the XML parser, especially quoted arguments
// inside attributes. Restore them before html/template parses the result.
func renderMJML(src string) (string, error) {
	prefix := "listmonk-action-"
	for strings.Contains(src, prefix) {
		prefix += "x"
	}
	var pairs []string
	src = mjmlAction.ReplaceAllStringFunc(src, func(action string) string {
		key := fmt.Sprintf("%s%d-end", prefix, len(pairs)/2)
		pairs = append(pairs, key, action)
		return key
	})
	out, err := mjml.Render(src)
	if err != nil || len(pairs) == 0 {
		return out, err
	}
	return strings.NewReplacer(pairs...).Replace(out), nil
}
