package main

import (
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	defaultBaseURL = "https://zdic.net"
	userAgent      = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) " +
		"AppleWebKit/537.36 (KHTML, like Gecko) Chrome/128 Safari/537.36"
)

// RE2-compatible expressions: no backreferences or lookarounds.
var (
	scriptRe      = regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script>`)
	styleRe       = regexp.MustCompile(`(?is)<style\b[^>]*>.*?</style>`)
	tagRe         = regexp.MustCompile(`<[^>]+>`)
	trailingTagRe = regexp.MustCompile(`<[^>]*$`)
	wsRe          = regexp.MustCompile(`[\s\v]+`)

	rowRe    = regexp.MustCompile(`(?s)<div class="(?:meta-row|word-pronun-row)"[^>]*>(.*?)</div>`)
	badgeRe  = regexp.MustCompile(`(?s)class="[^"]*meta-badge[^"]*"[^>]*>(.*?)</span>`)
	defRe    = regexp.MustCompile(`(?s)class="xxjs-item__def"[^>]*>(.*?)</div>`)
	xxTextRe = regexp.MustCompile(`(?s)class="xxjs-item__text"[^>]*>(.*?)</div>`)
	engRe    = regexp.MustCompile(`(?s)class="xxjs-english__text"[^>]*>(.*?)</span>`)
	titleRe  = regexp.MustCompile(`(?s)<title>(.*?)</title>`)
	hrefLink = regexp.MustCompile(`(?s)href="(/(?:hans|hant|cy|ci)/[^"]+)"[^>]*>(.*?)</a>`)
)

type zdicError struct {
	Msg string
}

func (e *zdicError) Error() string { return e.Msg }

type metaPair [2]string

type result struct {
	Word        string     `json:"word"`
	Found       bool       `json:"found"`
	URL         string     `json:"url"`
	Title       string     `json:"title"`
	Pinyin      string     `json:"pinyin"`
	Zhuyin      string     `json:"zhuyin"`
	Meta        []metaPair `json:"meta"`
	Definitions []string   `json:"definitions"`
	English     string     `json:"english"`
	Source      string     `json:"source"`
	Suggestions []string   `json:"suggestions,omitempty"`
}

type zdicClient struct {
	baseURL    string
	httpClient *http.Client
}

func newZdicClient(base string) *zdicClient {
	return &zdicClient{
		baseURL:    strings.TrimRight(base, "/"),
		httpClient: &http.Client{Timeout: 25 * time.Second},
	}
}

// text strips scripts/styles/tags, unescapes entities, and collapses whitespace.
func textOf(s string) string {
	s = scriptRe.ReplaceAllString(s, " ")
	s = styleRe.ReplaceAllString(s, " ")
	s = tagRe.ReplaceAllString(s, " ")
	s = trailingTagRe.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	return strings.TrimSpace(wsRe.ReplaceAllString(s, " "))
}

// metaPairs collects <span class="meta-badge">label</span> / value pairs inside each row container.
func metaPairs(page string) []metaPair {
	out := []metaPair{}
	seen := map[metaPair]bool{}
	for _, rowMatch := range rowRe.FindAllStringSubmatch(page, -1) {
		row := rowMatch[1]
		marks := badgeRe.FindAllStringSubmatchIndex(row, -1)
		for i, m := range marks {
			label := textOf(row[m[2]:m[3]])
			end := len(row)
			if i+1 < len(marks) {
				end = marks[i+1][0]
			}
			value := strings.Trim(textOf(row[m[1]:end]), " |")
			if label == "" || value == "" || utf8.RuneCountInString(value) > 80 {
				continue
			}
			p := metaPair{label, value}
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	return out
}

func parseDefs(page string) []string {
	out := []string{}
	for _, m := range defRe.FindAllStringSubmatch(page, -1) {
		if d := textOf(m[1]); d != "" {
			out = append(out, d)
		}
	}
	if len(out) == 0 {
		for _, m := range xxTextRe.FindAllStringSubmatch(page, -1) {
			if d := textOf(m[1]); d != "" {
				out = append(out, d)
			}
		}
	}
	return out
}

func parseEnglish(page string) string {
	m := engRe.FindStringSubmatch(page)
	if m == nil {
		return ""
	}
	return textOf(m[1])
}

func parseTitle(page string) string {
	m := titleRe.FindStringSubmatch(page)
	if m == nil {
		return ""
	}
	return textOf(m[1])
}

func searchLinks(page string, limit int) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, m := range hrefLink.FindAllStringSubmatch(page, -1) {
		href := m[1]
		name := textOf(m[2])
		if name != "" && !seen[href] {
			seen[href] = true
			out = append(out, name)
		}
		if len(out) >= limit {
			break
		}
	}
	return out
}

// fetch returns (body, finalURL, statusCode, error). Non-2xx responses have body=nil and no Go error.
func (c *zdicClient) fetch(rawURL string) ([]byte, string, int, error) {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, rawURL, 0, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, rawURL, 0, err
	}
	defer resp.Body.Close()
	finalURL := rawURL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, finalURL, resp.StatusCode, nil
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, finalURL, resp.StatusCode, err
	}
	return b, finalURL, resp.StatusCode, nil
}

func (c *zdicClient) lookup(word string, traditional bool, links bool, locale string) (*result, *zdicError) {
	word = strings.TrimSpace(word)
	if word == "" {
		return nil, &zdicError{Msg: tr(locale, "err.need_word", nil)}
	}

	path := "hans"
	if traditional {
		path = "hant"
	}
	entryURL := c.baseURL + "/" + path + "/" + url.PathEscape(word)
	body, finalURL, status, err := c.fetch(entryURL)
	if err != nil {
		return nil, &zdicError{Msg: tr(locale, "err.network", map[string]string{"reason": err.Error()})}
	}
	page := ""
	if body != nil {
		page = string(body)
	} else if status != http.StatusNotFound {
		return nil, &zdicError{Msg: tr(locale, "err.http", map[string]string{"status": fmt.Sprint(status)})}
	}

	found := body != nil
	pairs := []metaPair{}
	defs := []string{}
	if found {
		pairs = metaPairs(page)
		defs = parseDefs(page)
		if len(pairs) == 0 && len(defs) == 0 {
			found = false
		}
	}

	res := &result{
		Word:        word,
		Found:       found,
		URL:         entryURL,
		Meta:        []metaPair{},
		Definitions: []string{},
		Source:      "zdic.net",
	}
	if found {
		res.URL = finalURL
		res.Title = parseTitle(page)
		res.Definitions = defs
		res.English = parseEnglish(page)
		for _, p := range pairs {
			switch p[0] {
			case "拼音":
				if res.Pinyin == "" {
					res.Pinyin = p[1]
				}
				res.Meta = append(res.Meta, p)
			case "注音":
				res.Zhuyin = p[1]
				res.Meta = append(res.Meta, p)
			default:
				res.Meta = append(res.Meta, p)
			}
		}
	}
	if !found && links {
		res.Suggestions = []string{}
		if sb, _, _, serr := c.fetch(c.baseURL + "/search/?q=" + url.PathEscape(word)); serr == nil && sb != nil {
			res.Suggestions = searchLinks(string(sb), 8)
		}
	}
	return res, nil
}
