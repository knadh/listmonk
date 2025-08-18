package models

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/preslavrachev/gomjml/mjml"
)

var (
	reMJML          = regexp.MustCompile(`^\s*(?:<!--[\s\S]*?-->\s*)*<mjml[\s>]`)
	reMJMLPreserve  = regexp.MustCompile(`(?s){{.*?}}|&(?:lt|gt);`)
	reComment       = regexp.MustCompile(`(?s)<!--.*?-->`)
	reTrackLinkExpr = regexp.MustCompile(`{{\s*TrackLink\s+"([^"]+)"(?:\s+\.)?\s*}}`)

	// html/template strips HTML comments, which would remove Outlook's conditional comments.
	mjmlComments = strings.NewReplacer("<!--", `{{ Safe "<!--" }}`, "<![endif]-->", `{{ Safe "<![endif]-->" }}`)

	// Children that the MJML renderer accepts in layout components. It silently drops
	// everything else, including text, losing content.
	mjmlLayout = map[string][]string{
		"mj-body":    {"mj-section", "mj-wrapper", "mj-hero", "mj-raw"},
		"mj-wrapper": {"mj-section", "mj-hero", "mj-raw"},
		"mj-section": {"mj-column", "mj-group", "mj-raw"},
		"mj-group":   {"mj-column", "mj-raw"},
		"mj-column":  nil,
		"mj-hero":    nil,
	}
)

const mjmlContent = "<mj-section><mj-column><mj-text>" + ContentTag + "</mj-text></mj-column></mj-section>"

// IsMJML checks whether a string is a complete MJML document.
func IsMJML(s string) bool {
	return reMJML.MatchString(s)
}

// compileMJML renders an MJML campaign body to HTML. Without a template (None), the body
// is a complete <mjml> document. Otherwise, it's inserted into the MJML template's content placeholder.
func compileMJML(tplBody, body string) (string, error) {
	switch {
	case tplBody == "":
		if strings.TrimSpace(body) == "" {
			return "", nil
		}
		if !IsMJML(body) {
			return "", errors.New("With the template None, the content should be a complete <mjml> document. Select an MJML template to use sections.")
		}
	case !IsMJML(tplBody):
		return "", errors.New("MJML content requires an MJML template or the template None.")
	case IsMJML(body):
		return "", errors.New("The selected template already has the <mjml> document. Use only sections in the content, or select the template None.")
	default:
		body = contentTag.ReplaceAllLiteralString(tplBody, body)
	}

	out, err := renderMJML(body)
	if err != nil {
		return "", err
	}

	return mjmlComments.Replace(out), nil
}

// validateMJMLTemplate checks that an MJML template has exactly one content placeholder in <mj-body>.
func validateMJMLTemplate(tplBody string) error {
	out, err := compileMJML(tplBody, mjmlContent)
	if err != nil {
		return err
	}
	if strings.Count(out, ContentTag) != 1 {
		return fmt.Errorf("MJML templates require exactly one %s placeholder directly inside <mj-body>", ContentTag)
	}
	return nil
}

// renderMJML renders an MJML document to HTML, preserving Go template expressions.
func renderMJML(src string) (string, error) {
	// The parser stops at the first </mjml> and silently ignores anything after it.
	if !strings.HasSuffix(strings.TrimSpace(src), "</mjml>") || strings.Count(src, "</mjml>") != 1 {
		return "", errors.New("error compiling MJML: expected a single <mjml> document")
	}

	// Preserve template expressions and prevent the parser from turning escaped text into tags.
	var exprs []string
	src = reMJMLPreserve.ReplaceAllStringFunc(src, func(s string) string {
		key := fmt.Sprintf("{{%d}}", len(exprs)/2)
		exprs = append(exprs, key, s)
		return key
	})

	res, err := mjml.RenderWithAST(src)
	if err != nil {
		return "", fmt.Errorf("error compiling MJML: %v", err)
	}
	bodies := res.AST.FindAllChildren("mj-body")
	if len(bodies) != 1 {
		return "", errors.New("error compiling MJML: expected a single <mj-body>")
	}
	for _, c := range res.AST.Children {
		if tag := c.GetTagName(); tag != "mj-head" && tag != "mj-body" {
			return "", fmt.Errorf("error compiling MJML: <%s> is not allowed outside <mj-body>", tag)
		}
	}
	if err := validateMJML(bodies[0]); err != nil {
		return "", fmt.Errorf("error compiling MJML: %v", err)
	}

	return strings.NewReplacer(exprs...).Replace(res.HTML), nil
}

// validateMJML checks the layout components for content that the renderer would drop.
func validateMJML(n *mjml.MJMLNode) error {
	tag := n.GetTagName()
	allowed, ok := mjmlLayout[tag]
	if !ok {
		// Content components keep everything up to their closing tag as raw HTML.
		if strings.Contains(n.Text, "<mj-") {
			return fmt.Errorf("<%s> contains MJML components. Check that it's closed", tag)
		}
		return nil
	}
	if strings.TrimSpace(reComment.ReplaceAllString(n.Text, "")) != "" {
		return fmt.Errorf("text directly inside <%s> is not displayed. Wrap it in <mj-text> or <mj-raw>", tag)
	}

	for _, c := range n.Children {
		ctag := c.GetTagName()
		_, isLayout := mjmlLayout[ctag]
		if (allowed == nil && isLayout) || (allowed != nil && !slices.Contains(allowed, ctag)) {
			return fmt.Errorf("<%s> is not allowed inside <%s>", ctag, tag)
		}
		if _, err := mjml.CreateComponent(c, nil); err != nil {
			return err
		}
		if err := validateMJML(c); err != nil {
			return err
		}
	}

	return nil
}
