package app

import (
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

type Preview struct {
	Title string
	Image string
	Error string
}

type PreviewFetcher struct {
	client *http.Client
}

func NewPreviewFetcher() *PreviewFetcher {
	return &PreviewFetcher{
		client: &http.Client{
			Timeout: 12 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 {
					return http.ErrUseLastResponse
				}
				return nil
			},
		},
	}
}

func (f *PreviewFetcher) FetchLinkPreview(rawURL string) Preview {
	html, err := f.fetchHTML(rawURL)
	if err != nil || strings.TrimSpace(html) == "" {
		return Preview{Error: "Could not fetch the URL."}
	}
	title := extractTitle(html)
	image := extractImage(html, rawURL)
	return Preview{
		Title: title,
		Image: image,
	}
}

func (f *PreviewFetcher) fetchHTML(rawURL string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.8")
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; LinkPreview/1.0; +https://example.local)")

	resp, err := f.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", err
	}
	return string(body), nil
}

func extractTitle(html string) string {
	if v := metaContent(html, "og:title"); v != "" {
		return decodeText(v)
	}
	reTitle := regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	m := reTitle.FindStringSubmatch(html)
	if len(m) < 2 {
		return ""
	}
	return decodeText(strings.TrimSpace(stripTags(m[1])))
}

func extractImage(html, pageURL string) string {
	if v := metaContent(html, "og:image"); v != "" {
		return ResolveAgainstBase(pageURL, decodeText(v))
	}
	if v := metaContent(html, "twitter:image"); v != "" {
		return ResolveAgainstBase(pageURL, decodeText(v))
	}
	return ""
}

func metaContent(html, property string) string {
	quoted := regexp.QuoteMeta(property)
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`(?is)<meta[^>]*\bproperty\s*=\s*["']` + quoted + `["'][^>]*\bcontent\s*=\s*["']([^"']+)["'][^>]*>`),
		regexp.MustCompile(`(?is)<meta[^>]*\bname\s*=\s*["']` + quoted + `["'][^>]*\bcontent\s*=\s*["']([^"']+)["'][^>]*>`),
		regexp.MustCompile(`(?is)<meta[^>]*\bcontent\s*=\s*["']([^"']+)["'][^>]*\bproperty\s*=\s*["']` + quoted + `["'][^>]*>`),
		regexp.MustCompile(`(?is)<meta[^>]*\bcontent\s*=\s*["']([^"']+)["'][^>]*\bname\s*=\s*["']` + quoted + `["'][^>]*>`),
	}
	for _, re := range patterns {
		m := re.FindStringSubmatch(html)
		if len(m) >= 2 {
			return strings.TrimSpace(m[1])
		}
	}
	return ""
}

func stripTags(v string) string {
	re := regexp.MustCompile(`(?is)<[^>]*>`)
	return re.ReplaceAllString(v, "")
}

func decodeText(v string) string {
	r := strings.NewReplacer(
		"&amp;", "&",
		"&lt;", "<",
		"&gt;", ">",
		"&quot;", "\"",
		"&#39;", "'",
		"&nbsp;", " ",
	)
	return strings.TrimSpace(r.Replace(v))
}
