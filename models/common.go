package models

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"html/template"
	"net/url"
	"regexp"
	"strings"

	"github.com/knadh/paginator/v2"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
	null "gopkg.in/volatiletech/null.v6"
)

// Enum values for various statuses.
const (
	// Headers attached to e-mails for bounce tracking.
	EmailHeaderSubscriberUUID = "X-Listmonk-Subscriber"
	EmailHeaderCampaignUUID   = "X-Listmonk-Campaign"

	// Standard e-mail headers.
	EmailHeaderDate        = "Date"
	EmailHeaderFrom        = "From"
	EmailHeaderSubject     = "Subject"
	EmailHeaderMessageId   = "Message-Id"
	EmailHeaderDeliveredTo = "Delivered-To"
	EmailHeaderReceived    = "Received"

	// TwoFA types.
	TwofaTypeNone = "none"
	TwofaTypeTOTP = "totp"

	// Resource names.
	ResourceCampaigns = "campaigns"
	ResourceLists     = "lists"

	// Analytics types.
	AnalyticsTypeViews           = "views"
	AnalyticsTypeClicks          = "clicks"
	AnalyticsTypeTotalViews      = "total_views"
	AnalyticsTypeTotalClicks     = "total_clicks"
	AnalyticsTypeBounces         = "bounces"
	AnalyticsTypeSubscriptions   = "subscriptions"
	AnalyticsTypeUnsubscriptions = "unsubscriptions"
	AnalyticsTypeLinks           = "links"

	// Analytics aggregation intervals.
	AnalyticsIntervalHour  = "hour"
	AnalyticsIntervalDay   = "day"
	AnalyticsIntervalWeek  = "week"
	AnalyticsIntervalMonth = "month"

	// Sort directions.
	OrderAsc  = "asc"
	OrderDesc = "desc"

	// Default sort field.
	FieldID        = "id"
	FieldCreatedAt = "created_at"
)

// regTplFunc represents contains a regular expression for wrapping and
// substituting a Go template function from the user's shorthand to a full
// function call.
type regTplFunc struct {
	regExp  *regexp.Regexp
	replace string
}

// RegexpTplTag matches a `{{ template "content" . }}` directive with any
// amount of internal whitespace.
var RegexpTplTag = regexp.MustCompile(`{{\s*template\s+"content"\s*\.\s*}}`)

var regTplFuncs = []regTplFunc{
	// Regular expression for matching {{ TrackLink "http://link.com" }} in the template
	// and substituting it with {{ TrackLink "http://link.com" . }} (the dot context)
	// before compilation. This is to make linking easier for users.
	{
		regExp:  regexp.MustCompile(`{{\s*TrackLink\s+"([^"]+)"\s*}}`),
		replace: `{{ TrackLink "$1" . }}`,
	},

	// Convert the shorthand https://google.com@TrackLink to {{ TrackLink ... }}.
	// This is for WYSIWYG editors that encode and break quotes {{ "" }} when inserted
	// inside <a href="{{ TrackLink "https://these-quotes-break" }}>.
	// This matches both ASCII URL chars and non-ASCII chars (excluding control chars and
	// Unicode whitespace).
	{
		regExp:  regexp.MustCompile(`(https?://(?:[A-Za-z0-9_\-.~!#$&'()*+,/:;=?@\[\]%]|[^\x00-\x9F\p{Z}])*)@TrackLink`),
		replace: `{{ TrackLink "$1" . }}`,
	},

	// Backwards compatibility for the previously documented preference-link shorthand.
	{
		regExp:  regexp.MustCompile(`{{\s*UnsubscribeURL(?:\s+\.)?\s*}}\?manage=true`),
		replace: `{{ ManageURL . }}`,
	},

	// Existing opt-in campaign bodies append list UUIDs to the template tag.
	// Include them in URL generation.
	{
		regExp:  regexp.MustCompile(`{{\s*OptinURL(?:\s+\.)?\s*}}(l=[a-fA-F0-9-]+(?:(?:&amp;|&)l=[a-fA-F0-9-]+)*)`),
		replace: `{{ OptinURL . "$1" }}`,
	},

	{
		regExp:  regexp.MustCompile(`{{(\s+)?(TrackView|UnsubscribeURL|ManageURL|OptinURL|MessageURL)(\s+)?}}`),
		replace: `{{ $2 . }}`,
	},
}

// markdown is a global instance of Markdown parser and renderer.
var markdown = goldmark.New(
	goldmark.WithParserOptions(
		parser.WithAutoHeadingID(),
	),
	goldmark.WithRendererOptions(
		html.WithXHTML(),
		html.WithUnsafe(),
	),
	goldmark.WithExtensions(
		extension.Table,
		extension.Strikethrough,
		extension.TaskList,
		extension.NewTypographer(
			extension.WithTypographicSubstitutions(extension.TypographicSubstitutions{
				extension.LeftDoubleQuote:  []byte(`"`),
				extension.RightDoubleQuote: []byte(`"`),
			}),
		),
	),
)

// Headers represents an array of string maps used to represent SMTP, HTTP headers etc.
// similar to url.Values{}
type Headers []map[string]string

// PageProps contains pagination and search metadata returned by JSON APIs
// and properties used by HTML views for rendering.
type PageProps struct {
	// Incoming + API output fields.
	Search  string `json:"search"`
	Query   string `json:"query"`
	Total   int    `json:"total"`
	PerPage int    `json:"per_page"`
	Page    int    `json:"page"`

	QueryParams url.Values    `json:"-"`
	Pagination  template.HTML `json:"-"`
}

// NewPageProps returns pagination metadata initialized from query params.
func NewPageProps(q url.Values, total, page, perPage int) PageProps {
	p := PageProps{
		Search:  q.Get("search"),
		Query:   q.Get("query"),
		Total:   total,
		PerPage: perPage,
		Page:    page,

		QueryParams: make(url.Values, len(q)),
	}

	for k, v := range q {
		p.QueryParams[k] = append([]string(nil), v...)
	}

	if perPage > 0 && total > perPage {
		pg := paginator.New(paginator.Opt{
			DefaultPerPage: perPage,
			MaxPerPage:     perPage,
			NumPageNums:    10,
			AllowAll:       true,
		}).New(page, perPage)
		pg.SetTotal(total)

		// Remove empty query params for cleaner page URLs.
		vals := make(url.Values, len(p.QueryParams))
		for key, value := range p.QueryParams {
			if len(value) == 0 {
				continue
			}

			f := make([]string, 0, len(value))
			for _, v := range value {
				if v != "" {
					f = append(f, v)
				}
			}

			if len(f) == 0 {
				continue
			}

			vals[key] = f
		}
		p.Pagination = template.HTML(pg.HTML("", vals))
	}

	return p
}

// Param returns a query parameter by key.
func (p PageProps) Param(key string) string {
	return p.QueryParams.Get(key)
}

// Encode returns the encoded query params without a leading "?".
func (p PageProps) Encode(exclude ...string) string {
	mp := make(map[string]struct{}, len(exclude))
	for _, key := range exclude {
		mp[key] = struct{}{}
	}

	out := make(url.Values, len(p.QueryParams))
	for key, vals := range p.QueryParams {
		if _, ok := mp[key]; ok {
			continue
		}
		for _, val := range vals {
			if val != "" {
				out.Add(key, val)
			}
		}
	}

	return out.Encode()
}

// SortLink returns a sorting link for field.
func (p PageProps) SortLink(path, field, label string) template.HTML {
	params := make(url.Values, len(p.QueryParams))
	for key, vals := range p.QueryParams {
		if key == "page" {
			continue
		}

		params[key] = append([]string(nil), vals...)
	}

	var (
		curField = p.Param("order_by")
		curOrd   = p.Param("order")
		ord      = OrderAsc
	)
	if curField == field && curOrd == OrderAsc {
		ord = OrderDesc
	}

	params.Set("order_by", field)
	params.Set("order", ord)

	href := path
	if query := (PageProps{QueryParams: params}).Encode(); query != "" {
		if strings.Contains(path, "?") {
			href += "&" + query
		} else {
			href += "?" + query
		}
	}

	attrs := fmt.Sprintf(`href="%s" data-sort-field="%s"`, template.HTMLEscapeString(href), template.HTMLEscapeString(field))
	if curField == field && (curOrd == OrderAsc || curOrd == OrderDesc) {
		attrs += fmt.Sprintf(` data-sorted="%s"`, template.HTMLEscapeString(curOrd))
	}

	return template.HTML(fmt.Sprintf(`<a %s>%s</a>`, attrs, template.HTMLEscapeString(label)))
}

// FormFields returns the HTML for hidden form fields for the current query params.
func (p PageProps) FormFields(exclude ...string) template.HTML {
	mp := make(map[string]struct{}, len(exclude))
	for _, key := range exclude {
		mp[key] = struct{}{}
	}

	var out strings.Builder
	for key, vals := range p.QueryParams {
		if len(vals) == 0 {
			continue
		}
		if _, ok := mp[key]; ok {
			continue
		}

		for _, value := range vals {
			if value != "" {
				fmt.Fprintf(&out, `<input type="hidden" name="%s" value="%s" />`, template.HTMLEscapeString(key), template.HTMLEscapeString(value))
			}
		}
	}

	return template.HTML(out.String())
}

// FilterURL returns the base path with the given filter param keys and other existing
// params except for "page" which is removed. Used in "clear filter X" links on admin
// pages that render results with arbitrary query filters.
func (p PageProps) FilterURL(base string, exclude ...string) string {
	query := p.Encode(append([]string{"page"}, exclude...)...)
	if query == "" {
		return base
	}

	if strings.Contains(base, "?") {
		return base + "&" + query
	}

	return base + "?" + query
}

// PageResults is a generic HTTP response container for paginated results of list of items.
type PageResults struct {
	Results any `json:"results"`
	PageProps
}

// Base holds common fields shared across models.
type Base struct {
	ID        int       `db:"id" json:"id"`
	CreatedAt null.Time `db:"created_at" json:"created_at"`
	UpdatedAt null.Time `db:"updated_at" json:"updated_at"`
}

// JSON is the wrapper for reading and writing arbitrary JSONB fields from the DB.
type JSON map[string]any

// StringIntMap is used to define DB Scan()s.
type StringIntMap map[string]int

// Value returns the JSON marshalled SubscriberAttribs.
func (s JSON) Value() (driver.Value, error) {
	return json.Marshal(s)
}

// Scan unmarshals JSONB from the DB.
func (s JSON) Scan(b any) error {
	if b == nil {
		s = make(JSON)
		return nil
	}

	if data, ok := b.([]byte); ok {
		return json.Unmarshal(data, &s)
	}
	return fmt.Errorf("could not not decode type %T -> %T", b, s)
}

// Scan unmarshals JSONB from the DB.
func (s StringIntMap) Scan(src any) error {
	if src == nil {
		s = make(StringIntMap)
		return nil
	}

	if data, ok := src.([]byte); ok {
		return json.Unmarshal(data, &s)
	}
	return fmt.Errorf("could not not decode type %T -> %T", src, s)
}

// Scan implements the sql.Scanner interface.
func (h *Headers) Scan(src any) error {
	var b []byte
	switch src := src.(type) {
	case []byte:
		b = src
	case string:
		b = []byte(src)
	case nil:
		return nil
	}

	if err := json.Unmarshal(b, h); err != nil {
		return err
	}

	return nil
}

// Value implements the driver.Valuer interface.
func (h Headers) Value() (driver.Value, error) {
	if h == nil {
		return nil, nil
	}

	if n := len(h); n > 0 {
		b, err := json.Marshal(h)
		if err != nil {
			return nil, err
		}

		return b, nil
	}

	return "[]", nil
}
