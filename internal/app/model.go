package app

import (
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

const ListPerPage = 20

type Link struct {
	ID        string `json:"id"`
	URL       string `json:"url"`
	Title     string `json:"title"`
	Image     string `json:"image"`
	Loved     bool   `json:"loved"`
	Liked     bool   `json:"liked"`
	CreatedAt string `json:"created_at"`
}

func NormalizeURL(raw string) (string, bool) {
	u := strings.TrimSpace(raw)
	if u == "" {
		return "", false
	}
	low := strings.ToLower(u)
	if !strings.HasPrefix(low, "http://") && !strings.HasPrefix(low, "https://") {
		u = "https://" + u
	}
	parsed, err := url.Parse(u)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", false
	}
	return u, true
}

func CanonicalURLKey(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme == "" {
		scheme = "https"
	}
	host := strings.ToLower(parsed.Hostname())
	port := parsed.Port()
	if port != "" {
		host += ":" + port
	}

	p := parsed.Path
	if p == "" || p == "/" {
		p = "/"
	} else {
		p = strings.TrimRight(p, "/")
		if p == "" {
			p = "/"
		}
	}

	if parsed.RawQuery != "" {
		return scheme + "://" + host + p + "?" + parsed.RawQuery
	}
	return scheme + "://" + host + p
}

func FindByID(links []Link, id string) int {
	for i, l := range links {
		if l.ID == id {
			return i
		}
	}
	return -1
}

func FindIndexByCanonicalURL(links []Link, key string, excludeID string) int {
	for i, l := range links {
		if excludeID != "" && l.ID == excludeID {
			continue
		}
		if l.URL == "" {
			continue
		}
		if CanonicalURLKey(l.URL) == key {
			return i
		}
	}
	return -1
}

func SortLinksByCreated(links []Link, order string) []Link {
	out := make([]Link, len(links))
	copy(out, links)
	slices.SortFunc(out, func(a, b Link) int {
		ta := linkCreatedTimestamp(a)
		tb := linkCreatedTimestamp(b)
		switch {
		case ta < tb:
			if strings.ToLower(order) == "asc" {
				return -1
			}
			return 1
		case ta > tb:
			if strings.ToLower(order) == "asc" {
				return 1
			}
			return -1
		default:
			return 0
		}
	})
	return out
}

func FilterLinksByReactions(links []Link, onlyLoved, onlyLiked bool) []Link {
	if !onlyLoved && !onlyLiked {
		return links
	}
	out := make([]Link, 0, len(links))
	for _, l := range links {
		if onlyLoved && onlyLiked {
			if l.Loved || l.Liked {
				out = append(out, l)
			}
			continue
		}
		if onlyLoved && l.Loved {
			out = append(out, l)
			continue
		}
		if onlyLiked && l.Liked {
			out = append(out, l)
		}
	}
	return out
}

func PaginateLinks(links []Link, page int) (slice []Link, total, currentPage, perPage int) {
	total = len(links)
	perPage = ListPerPage
	totalPages := max(1, int((total+perPage-1)/perPage))
	if page < 1 {
		page = 1
	}
	if page > totalPages {
		page = totalPages
	}
	start := (page - 1) * perPage
	end := min(start+perPage, total)
	if start > total {
		start = total
	}
	return links[start:end], total, page, perPage
}

func linkCreatedTimestamp(l Link) int64 {
	if strings.TrimSpace(l.CreatedAt) == "" {
		return 0
	}
	t, err := time.Parse(time.RFC3339, l.CreatedAt)
	if err != nil {
		return 0
	}
	return t.Unix()
}

func ResolveAgainstBase(baseURL, relative string) string {
	relative = strings.TrimSpace(relative)
	if relative == "" {
		return ""
	}
	lr := strings.ToLower(relative)
	if strings.HasPrefix(lr, "http://") || strings.HasPrefix(lr, "https://") {
		return relative
	}
	if strings.HasPrefix(relative, "//") {
		u, err := url.Parse(baseURL)
		if err != nil || u.Scheme == "" {
			return "https:" + relative
		}
		return u.Scheme + ":" + relative
	}
	base, err := url.Parse(baseURL)
	if err != nil {
		return relative
	}
	if strings.HasPrefix(relative, "/") {
		return base.Scheme + "://" + base.Host + relative
	}
	basePath := base.Path
	if basePath == "" {
		basePath = "/"
	}
	base.Path = path.Join(path.Dir(basePath), relative)
	base.RawQuery = ""
	base.Fragment = ""
	return base.String()
}

func ParsePage(v any) int {
	switch t := v.(type) {
	case float64:
		return int(t)
	case int:
		return t
	case string:
		n, _ := strconv.Atoi(t)
		return n
	default:
		return 1
	}
}
