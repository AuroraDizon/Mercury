package main

// Report a bug: a page on GitHub with what was written already filled in.

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

func bugPage(title, what string) string {
	clip := func(s string, n int) string {
		if r := []rune(strings.TrimSpace(s)); len(r) > n {
			return string(r[:n]) + "…"
		} else {
			return string(r)
		}
	}
	on := ", Windows build " + strconv.Itoa(int(winBuild()))
	if inPhone() {
		on = " for Android"
	}
	body := clip(scrub(what), 3000) + "\n\nMercury " + appVersion + on
	return "https://github.com/" + project + "/issues/new?title=" + url.QueryEscape(clip(scrub(title), 100)) + "&body=" + url.QueryEscape(body)
}

var (
	addresses = regexp.MustCompile(`\b\d{1,3}(\.\d{1,3}){3}(:\d+)?\b|\[?\b[0-9a-fA-F]{1,4}(:[0-9a-fA-F]{0,4}){3,7}\]?(:\d+)?`)
	accounts  = regexp.MustCompile(`(?i)([a-z]:[\\/]users[\\/]|/home/)[^\\/:"' ]+`)
)

// scrub takes addresses and the name of the account out
func scrub(s string) string {
	return accounts.ReplaceAllString(addresses.ReplaceAllString(s, "(address)"), "${1}…")
}
