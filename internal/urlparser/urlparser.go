package urlparser

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

func isDomain(value string) bool {
	if value == "" {
		return false
	}
	host := strings.TrimSpace(value)
	host = strings.Trim(host, "[]")
	if idx := strings.Index(host, ":"); idx >= 0 {
		host = host[:idx]
	}
	if !strings.Contains(host, ".") {
		return false
	}
	if net.ParseIP(host) != nil {
		return false
	}
	return true
}

func decodeB64(data string) string {
	data = strings.TrimSpace(data)
	data = strings.ReplaceAll(data, "-", "+")
	data = strings.ReplaceAll(data, "_", "/")
	if pad := len(data) % 4; pad != 0 {
		data += strings.Repeat("=", 4-pad)
	}
	decoded, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return ""
	}
	return string(decoded)
}

func parseSingleLink(link string) string {
	link = strings.TrimSpace(link)
	if link == "" {
		return ""
	}

	if strings.HasPrefix(link, "vmess://") {
		decoded := decodeB64(link[8:])
		var cfg map[string]interface{}
		if err := json.Unmarshal([]byte(decoded), &cfg); err != nil {
			return ""
		}
		for _, key := range []string{"sni", "host", "add"} {
			if val, ok := cfg[key].(string); ok && isDomain(val) {
				return strings.ToLower(strings.TrimSpace(val))
			}
		}
		return ""
	}

	parsed, err := url.Parse(link)
	if err != nil {
		return ""
	}
	scheme := strings.ToLower(parsed.Scheme)
	params := parsed.Query()

	switch scheme {
	case "vless", "trojan", "hy2", "hysteria2":
		for _, key := range []string{"sni", "host", "peer"} {
			if vals := params[key]; len(vals) > 0 && isDomain(vals[0]) {
				return strings.ToLower(strings.TrimSpace(vals[0]))
			}
		}
		if parsed.Hostname() != "" && isDomain(parsed.Hostname()) {
			return strings.ToLower(parsed.Hostname())
		}
	case "ss":
		if pluginVals := params["plugin"]; len(pluginVals) > 0 {
			plugin, _ := url.QueryUnescape(pluginVals[0])
			for _, part := range strings.Split(plugin, ";") {
				if strings.HasPrefix(part, "obfs-host=") || strings.HasPrefix(part, "host=") {
					val := part[strings.Index(part, "=")+1:]
					if isDomain(val) {
						return strings.ToLower(strings.TrimSpace(val))
					}
				}
			}
		}
		if parsed.Hostname() != "" && isDomain(parsed.Hostname()) {
			return strings.ToLower(parsed.Hostname())
		}
	}
	return ""
}

func ExtractDomains(source string) ([]string, error) {
	text := strings.TrimSpace(source)

	if strings.HasPrefix(text, "http://") || strings.HasPrefix(text, "https://") {
		client := &http.Client{Timeout: 10 * time.Second}
		req, err := http.NewRequest("GET", text, nil)
		if err != nil {
			return nil, fmt.Errorf("request: %w", err)
		}
		req.Header.Set("User-Agent", "NeoDPI/1.0")
		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("fetch: %w", err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("read body: %w", err)
		}
		text = strings.TrimSpace(string(body))
	}

	if !strings.Contains(text, "://") {
		decoded := decodeB64(text)
		if strings.Contains(decoded, "://") {
			text = decoded
		}
	}

	domainSet := make(map[string]struct{})
	for _, line := range strings.Split(text, "\n") {
		if domain := parseSingleLink(line); domain != "" {
			domainSet[domain] = struct{}{}
		}
	}

	domains := make([]string, 0, len(domainSet))
	for d := range domainSet {
		domains = append(domains, d)
	}
	sort.Strings(domains)
	return domains, nil
}