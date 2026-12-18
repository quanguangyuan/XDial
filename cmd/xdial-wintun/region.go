package main

import (
	"context"
	"io"
	"net/http"
	"strings"
	"time"
)

const appleGCC = "https://gspe1-ssl.ls.apple.com/pep/gcc"
const cloudflareTrace = "https://www.cloudflare.com/cdn-cgi/trace"

func regionCode(body string, trace bool) string {
	if trace {
		var code string
		for _, line := range strings.Split(body, "\n") {
			if value, ok := strings.CutPrefix(strings.TrimSpace(line), "loc="); ok {
				if code != "" {
					return ""
				}
				code = value
			}
		}
		body = code
	}
	code := strings.ToUpper(strings.TrimSpace(body))
	if !validRegion(code) || code == "XX" {
		return ""
	}
	return code
}

// One request per provider. Never follow a captive portal or persist a trace.
func fetchRegion(ctx context.Context, client *http.Client, url string) string {
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if e != nil {
		return ""
	}
	res, e := client.Do(req)
	if e != nil {
		return ""
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return ""
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, 4097))
	if e != nil || len(b) > 4096 {
		return ""
	}
	return regionCode(string(b), url == cloudflareTrace)
}
func lookupRegion(parent context.Context, delay time.Duration, fetch func(context.Context, string) string) string {
	ctx, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()
	answers := make(chan string, 2)
	start := func(url string) { go func() { answers <- fetch(ctx, url) }() }
	start(appleGCC)
	timer := time.NewTimer(delay)
	defer timer.Stop()
	stagger := timer.C
	for done := 0; done < 2; {
		select {
		case <-ctx.Done():
			return ""
		case <-stagger:
			stagger = nil
			start(cloudflareTrace)
		case code := <-answers:
			done++
			if ctx.Err() != nil {
				return ""
			}
			if code != "" {
				return code
			}
			if stagger != nil {
				stagger = nil
				start(cloudflareTrace)
			}
		}
	}
	return ""
}
