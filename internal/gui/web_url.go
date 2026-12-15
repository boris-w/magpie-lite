package gui

import (
	"net/url"
	"os"
	"strings"
)

// WebURL is MAGPIE_WEB_URL, magpie web's own address behind a reverse
// proxy (https:// when it names no scheme), without its trailing slash;
// "" when it isn't set or isn't a plain http(s) address.
func WebURL() string {
	v := strings.TrimSpace(os.Getenv("MAGPIE_WEB_URL"))
	if v == "" {
		return ""
	}
	if !strings.Contains(v, "://") {
		v = "https://" + v
	}
	u, err := url.Parse(v)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return ""
	}
	return strings.TrimRight(u.String(), "/")
}
