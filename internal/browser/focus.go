package browser

import "strings"

// isBrowserAdminTitle recognizes the default-browser window title produced by
// the admin page. Browser titles vary by locale and vendor, so this is a
// best-effort match rather than a tab-control API.
func isBrowserAdminTitle(title string) bool {
	lower := strings.ToLower(strings.TrimSpace(title))
	if lower == "evergate" {
		return true
	}
	if !strings.HasPrefix(lower, "evergate") {
		return false
	}
	rest := strings.TrimPrefix(lower, "evergate")
	separator := ""
	for _, candidate := range []string{" - ", " — ", " – "} {
		if strings.HasPrefix(rest, candidate) {
			separator = candidate
			break
		}
	}
	if separator == "" {
		return false
	}
	rest = strings.TrimPrefix(rest, separator)
	for _, browserName := range []string{"chrome", "chromium", "edge", "firefox", "brave", "opera", "vivaldi"} {
		if strings.Contains(rest, browserName) {
			return true
		}
	}
	return false
}
