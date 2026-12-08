package web

import (
	"encoding/xml"
	"net/http"
	"time"
)

// robots keeps crawlers off signed-in, form and machine-only URLs; pages without a canonical URL also
// carry a noindex meta tag (layout.templ), so this list only saves crawl budget. Pages with share
// previews (invites, kukis, /og/) stay allowed: link-preview bots such as Twitterbot obey robots.txt.
func (s *Server) robots(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Write([]byte(`User-agent: *
Disallow: /api/
Disallow: /auth/
Disallow: /internal/
Disallow: /login
Disallow: /onboarding
Disallow: /settings/
Disallow: /notifications
Disallow: /invites
Disallow: /saved
Disallow: /following
Disallow: /search
Disallow: /write
Disallow: /tracks/
Disallow: /slop-reasons
Disallow: /*/edit

Sitemap: ` + s.cfg.AppURL + `/sitemap.xml
`))
}

// bingSiteAuth proves to Bing Webmaster Tools that we own the site.
func bingSiteAuth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Write([]byte(`<?xml version="1.0"?>
<users>
	<user>07D581470670AB053CA0FD7C8D1763C1</user>
</users>
`))
}

type sitemapURLSet struct {
	XMLName xml.Name     `xml:"urlset"`
	NS      string       `xml:"xmlns,attr"`
	URLs    []sitemapURL `xml:"url"`
}

type sitemapURL struct {
	Loc     string `xml:"loc"`
	Lastmod string `xml:"lastmod,omitempty"`
}

// sitemap lists the site's own pages, then every public kuki, track, profile and topic.
func (s *Server) sitemap(w http.ResponseWriter, r *http.Request) {
	set := sitemapURLSet{NS: "http://www.sitemaps.org/schemas/sitemap/0.9"}
	for _, path := range []string{"/", "/explore", "/rules", "/privacy"} {
		set.URLs = append(set.URLs, sitemapURL{Loc: s.cfg.AppURL + path})
	}
	if s.discover != nil {
		rows, err := s.discover.Sitemap(r.Context())
		if err != nil {
			s.fail(w, r, err)
			return
		}
		for _, row := range rows {
			set.URLs = append(set.URLs, sitemapURL{Loc: s.cfg.AppURL + row.Path, Lastmod: row.Lastmod.UTC().Format(time.RFC3339)})
		}
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Write([]byte(xml.Header))
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	enc.Encode(set)
}
