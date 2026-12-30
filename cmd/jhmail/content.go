package main

import (
	"html"
	"net"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	xhtml "golang.org/x/net/html"
)

var allowedTags = strings.Fields("p div span pre code b strong em i u s small sub sup blockquote h1 h2 h3 h4 h5 h6 ul ol li table tr td th thead tbody tfoot a br hr")
var dropTags = strings.Fields("script style iframe object svg math template noscript title textarea head canvas video audio select button")
var riskyExt = strings.Fields(".exe .cmd .bat .com .dll .msi .msix .scr .ps1 .psm1 .js .jse .vbs .vbe .wsf .hta .lnk .url .scf .jar .apk .iso .img .dmg .reg .chm .sh .svg .html .htm .xhtml .docm .xlsm .pptm .one .desktop .app .gadget .pif .ws .wsh .cpl .sct")

func dangerous(name, mime string) bool {
	mime = strings.ToLower(mime)
	ext := strings.ToLower(filepath.Ext(safeName(name)))
	return slices.Contains(riskyExt, ext) || strings.Contains(mime, "executable") || strings.Contains(mime, "msdownload") || strings.Contains(mime, "javascript") || strings.Contains(mime, "macroenabled") || strings.Contains(mime, "x-dosexec") || strings.HasPrefix(mime, "text/html") || strings.HasPrefix(mime, "image/svg")
}

func attribute(t xhtml.Token, name string) string {
	for _, attr := range t.Attr {
		if attr.Key == name && attr.Namespace == "" {
			return attr.Val
		}
	}
	return ""
}

func webLink(link string) (string, bool) {
	if len(link) > 2048 || strings.IndexFunc(link, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) || unicode.In(r, unicode.Cf) }) >= 0 {
		return "", true
	}
	u, err := url.Parse(link)
	if err != nil || u.User != nil || u.Hostname() == "" || u.Opaque != "" || (u.Scheme != "https" && u.Scheme != "http") || strings.Contains(link, "\\") {
		return "", true
	}
	host := strings.ToLower(u.Hostname())
	if !strings.Contains(host, ".") || net.ParseIP(host) != nil || strings.HasSuffix(host, ".local") {
		return "", true
	}
	return u.String(), strings.Contains(host, "xn--") || u.Scheme == "http"
}

func filterHTML(body string) (string, string, bool, bool) {
	var out, plain strings.Builder
	tokens := xhtml.NewTokenizer(strings.NewReader(body))
	stack := make([]string, 0, 32)
	suppressed := ""
	repeated := 0
	remote, risk := false, false
	linkHost := ""
	for n := 0; n < 30000 && out.Len() < 1<<20; n++ {
		kind := tokens.Next()
		if kind == xhtml.ErrorToken {
			break
		}
		if kind == xhtml.CommentToken || kind == xhtml.DoctypeToken {
			continue
		}
		t := tokens.Token()
		name := t.Data
		if suppressed != "" {
			if name == suppressed {
				if kind == xhtml.StartTagToken {
					repeated++
				}
				if kind == xhtml.EndTagToken {
					repeated--
					if repeated == 0 {
						suppressed = ""
					}
				}
			}
			continue
		}
		switch kind {
		case xhtml.TextToken:
			if linkHost != "" {
				text := strings.TrimSpace(name)
				if displayed, err := url.Parse(text); err == nil && displayed.Hostname() != "" && !strings.EqualFold(displayed.Hostname(), linkHost) {
					risk = true
				}
			}
			out.WriteString(html.EscapeString(name))
			plain.WriteString(name)
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			if slices.Contains(dropTags, name) {
				if kind == xhtml.StartTagToken {
					suppressed = name
					repeated = 1
				}
				continue
			}
			if name == "img" {
				remote = true
				if alt := attribute(t, "alt"); alt != "" {
					out.WriteString(html.EscapeString(alt))
					plain.WriteString(alt)
				}
				continue
			}
			if !slices.Contains(allowedTags, name) || len(stack) >= 40 {
				continue
			}
			if name == "br" || name == "hr" || name == "p" || name == "div" || name == "li" || name == "tr" {
				plain.WriteByte('\n')
			}
			out.WriteString("<" + name)
			if name == "a" {
				href, suspect := webLink(attribute(t, "href"))
				if suspect {
					risk = true
				}
				if href != "" {
					u, _ := url.Parse(href)
					linkHost = u.Hostname()
					out.WriteString(" href=\"" + html.EscapeString(href) + "\" rel=\"noopener noreferrer nofollow\" target=\"_blank\" title=\"" + html.EscapeString(linkHost) + "\"")
				}
			}
			out.WriteByte('>')
			if name != "br" && name != "hr" {
				if kind == xhtml.SelfClosingTagToken {
					out.WriteString("</" + name + ">")
				} else {
					stack = append(stack, name)
				}
			}
		case xhtml.EndTagToken:
			for i := len(stack) - 1; i >= 0; i-- {
				if stack[i] != name {
					continue
				}
				for j := len(stack) - 1; j >= i; j-- {
					if stack[j] == "a" {
						linkHost = ""
					}
					out.WriteString("</" + stack[j] + ">")
				}
				stack = stack[:i]
				break
			}
		}
	}
	for i := len(stack) - 1; i >= 0; i-- {
		out.WriteString("</" + stack[i] + ">")
	}
	return out.String(), strings.TrimSpace(plain.String()), remote, risk
}
