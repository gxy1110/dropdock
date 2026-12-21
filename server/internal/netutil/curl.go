package netutil

import (
	"errors"
	"strings"
)

type ParsedCURL struct {
	URL         string            `json:"url"`
	Method      string            `json:"method"`
	Headers     map[string]string `json:"headers"`
	ProxyURL    string            `json:"proxy_url,omitempty"`
	InsecureTLS bool              `json:"insecure_tls,omitempty"`
}

// ParseCURL parses a browser "Copy as cURL" command (bash or Windows cmd)
// and extracts URL, headers, cookies, user-agent, referer, proxy, and TLS flag.
func ParseCURL(input string) (*ParsedCURL, error) {
	cleaned := strings.TrimSpace(input)
	if cleaned == "" {
		return nil, errors.New("empty curl command")
	}

	// Normalize bash (`\`) and cmd (`^`) line continuations
	cleaned = strings.ReplaceAll(cleaned, "\r\n", "\n")
	cleaned = strings.ReplaceAll(cleaned, "\\\n", " ")
	cleaned = strings.ReplaceAll(cleaned, "^\n", " ")
	// Unescape Windows cmd caret escapes like ^" or ^&
	if strings.Contains(cleaned, `^"`) || strings.Contains(cleaned, "^&") {
		cleaned = strings.ReplaceAll(cleaned, `^"`, `"`)
		cleaned = strings.ReplaceAll(cleaned, "^&", "&")
		cleaned = strings.ReplaceAll(cleaned, "^%", "%")
		cleaned = strings.ReplaceAll(cleaned, "^=", "=")
		cleaned = strings.ReplaceAll(cleaned, "^^", "^")
	}

	tokens := shellSplit(cleaned)
	if len(tokens) == 0 {
		return nil, errors.New("could not parse curl tokens")
	}

	res := &ParsedCURL{
		Method:  "GET",
		Headers: make(map[string]string),
	}

	start := 0
	if strings.EqualFold(tokens[0], "curl") || strings.EqualFold(tokens[0], "curl.exe") {
		start = 1
	}

	var cookies []string

	for i := start; i < len(tokens); i++ {
		tok := tokens[i]
		switch tok {
		case "-H", "--header":
			if i+1 < len(tokens) {
				i++
				if k, v, ok := splitHeader(tokens[i]); ok {
					lk := strings.ToLower(k)
					if lk == "cookie" {
						cookies = append(cookies, v)
					} else if !strings.HasPrefix(lk, ":") && lk != "accept-encoding" && lk != "content-length" && lk != "host" && lk != "connection" {
						res.Headers[k] = v
					}
				}
			}
		case "-b", "--cookie":
			if i+1 < len(tokens) {
				i++
				cookies = append(cookies, tokens[i])
			}
		case "-A", "--user-agent":
			if i+1 < len(tokens) {
				i++
				res.Headers["User-Agent"] = tokens[i]
			}
		case "-e", "--referer":
			if i+1 < len(tokens) {
				i++
				res.Headers["Referer"] = tokens[i]
			}
		case "-X", "--request":
			if i+1 < len(tokens) {
				i++
				res.Method = strings.ToUpper(tokens[i])
			}
		case "--url":
			if i+1 < len(tokens) {
				i++
				res.URL = tokens[i]
			}
		case "-x", "--proxy":
			if i+1 < len(tokens) {
				i++
				res.ProxyURL = tokens[i]
			}
		case "-k", "--insecure":
			res.InsecureTLS = true
		case "-d", "--data", "--data-raw", "--data-binary", "--data-urlencode", "-o", "--output", "-u", "--user", "--connect-timeout", "-m", "--max-time":
			// Skip argument value of ignored flags
			if i+1 < len(tokens) {
				i++
			}
		default:
			if strings.HasPrefix(tok, "--url=") {
				res.URL = strings.TrimPrefix(tok, "--url=")
			} else if strings.HasPrefix(tok, "-H") && len(tok) > 2 {
				if k, v, ok := splitHeader(tok[2:]); ok {
					res.Headers[k] = v
				}
			} else if strings.HasPrefix(tok, "http://") || strings.HasPrefix(tok, "https://") {
				if res.URL == "" {
					res.URL = tok
				}
			}
		}
	}

	if len(cookies) > 0 {
		res.Headers["Cookie"] = strings.Join(cookies, "; ")
	}
	if res.URL == "" {
		return nil, errors.New("no http/https URL found in curl command")
	}
	return res, nil
}

func splitHeader(raw string) (string, string, bool) {
	idx := strings.IndexByte(raw, ':')
	if idx <= 0 {
		return "", "", false
	}
	k := strings.TrimSpace(raw[:idx])
	v := strings.TrimSpace(raw[idx+1:])
	if k == "" {
		return "", "", false
	}
	return k, v, true
}

func shellSplit(s string) []string {
	var tokens []string
	var cur strings.Builder
	inSingle := false
	inDouble := false
	inAnsi := false
	hasTok := false

	for i := 0; i < len(s); i++ {
		c := s[i]
		if inAnsi {
			if c == '\\' && i+1 < len(s) {
				i++
				switch s[i] {
				case 'n':
					cur.WriteByte('\n')
				case 'r':
					cur.WriteByte('\r')
				case 't':
					cur.WriteByte('\t')
				default:
					cur.WriteByte(s[i])
				}
				continue
			}
			if c == '\'' {
				inAnsi = false
				continue
			}
			cur.WriteByte(c)
			continue
		}
		if inSingle {
			if c == '\'' {
				inSingle = false
				continue
			}
			cur.WriteByte(c)
			continue
		}
		if inDouble {
			if c == '\\' && i+1 < len(s) && (s[i+1] == '"' || s[i+1] == '\\' || s[i+1] == '$') {
				i++
				cur.WriteByte(s[i])
				continue
			}
			if c == '"' {
				inDouble = false
				continue
			}
			cur.WriteByte(c)
			continue
		}

		// Outside quotes
		if c == '$' && i+1 < len(s) && s[i+1] == '\'' {
			inAnsi = true
			hasTok = true
			i++
			continue
		}
		if c == '\'' {
			inSingle = true
			hasTok = true
			continue
		}
		if c == '"' {
			inDouble = true
			hasTok = true
			continue
		}
		if c == '\\' && i+1 < len(s) {
			i++
			cur.WriteByte(s[i])
			hasTok = true
			continue
		}
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			if hasTok {
				tokens = append(tokens, cur.String())
				cur.Reset()
				hasTok = false
			}
			continue
		}
		cur.WriteByte(c)
		hasTok = true
	}
	if hasTok {
		tokens = append(tokens, cur.String())
	}
	return tokens
}
