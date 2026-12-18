package libbox

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

const maxFailureDetailRunes = 600

var (
	// Errors quote URLs with %q, so a quoted URL runs to its unescaped closing
	// quote. Bare URLs end at whitespace; apostrophes are valid inside a path.
	failureURL    = regexp.MustCompile(`"[A-Za-z][A-Za-z0-9+.-]*://(?:\\.|[^"\\])*"|[A-Za-z][A-Za-z0-9+.-]*://[^\s"]+`)
	failureSecret = regexp.MustCompile(`(?i)((?:password|passwd|token|secret|auth[_-]?key|private[_-]?key|cookie|authorization)["']?\s*[=:]\s*(?:(?:bearer|basic)\s+)?)[^\s,;&]+`)
	failureTSKey  = regexp.MustCompile(`tskey-[A-Za-z0-9_-]+`)
)

// DescribeFailure makes failure text safe to show and log on the device: URLs
// keep only scheme and host, and credential values are masked.
func DescribeFailure(text string) string {
	text = failureURL.ReplaceAllStringFunc(text, func(raw string) string {
		if strings.HasPrefix(raw, `"`) {
			return `"` + redactURL(raw[1:len(raw)-1]) + `"`
		}
		trailing := raw[len(strings.TrimRight(raw, ":,.)]'")):]
		return redactURL(strings.TrimSuffix(raw, trailing)) + trailing
	})
	text = failureSecret.ReplaceAllString(text, "${1}***")
	text = failureTSKey.ReplaceAllString(text, "tskey-***")
	runes := []rune(strings.TrimSpace(text))
	if len(runes) > maxFailureDetailRunes {
		return string(runes[:maxFailureDetailRunes]) + "…"
	}
	return string(runes)
}

func redactURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || parsed.Scheme == "file" {
		return "<address>"
	}
	return parsed.Scheme + "://" + parsed.Host
}

// failureDetail joins the cause chain, including causes that redactedFailure
// leaves out of Error(). Wrappers that already quote their cause add nothing.
func failureDetail(err error) string {
	var parts []string
	for ; err != nil; err = errors.Unwrap(err) {
		message := err.Error()
		if len(parts) == 0 || !strings.Contains(parts[len(parts)-1], message) {
			parts = append(parts, message)
		}
	}
	return DescribeFailure(strings.Join(parts, ": "))
}
