package common

import (
	"net"
	"net/url"
	"strings"
)

const ApiOnlyDomainsOptionKey = "ApiOnlyDomains"

func NormalizeDomainForMatch(raw string) string {
	host := strings.ToLower(strings.TrimSpace(raw))
	if host == "" {
		return ""
	}
	if idx := strings.Index(host, ","); idx >= 0 {
		host = strings.TrimSpace(host[:idx])
	}
	if strings.HasPrefix(host, "http://") || strings.HasPrefix(host, "https://") {
		if parsed, err := url.Parse(host); err == nil && parsed.Host != "" {
			host = parsed.Host
		}
	} else {
		host = strings.TrimPrefix(host, "//")
		if idx := strings.IndexAny(host, "/?#"); idx >= 0 {
			host = host[:idx]
		}
	}

	if splitHost, _, err := net.SplitHostPort(host); err == nil {
		host = splitHost
	} else if idx := strings.LastIndex(host, ":"); idx > 0 && strings.Count(host, ":") == 1 {
		if isNumericPort(host[idx+1:]) {
			host = host[:idx]
		}
	}

	host = strings.Trim(host, "[]")
	return strings.TrimSuffix(strings.TrimSpace(host), ".")
}

func ParseDomainList(raw string) []string {
	raw = strings.NewReplacer("\n", ",", "\r", ",", ";", ",", "，", ",", "、", ",").Replace(raw)
	seen := make(map[string]bool)
	domains := make([]string, 0)
	for _, part := range strings.Split(raw, ",") {
		domain := NormalizeDomainForMatch(part)
		if domain == "" || seen[domain] {
			continue
		}
		seen[domain] = true
		domains = append(domains, domain)
	}
	return domains
}

func NormalizeDomainList(raw string) string {
	return strings.Join(ParseDomainList(raw), ",")
}

func GetApiOnlyDomains() []string {
	OptionMapRWMutex.RLock()
	raw := OptionMap[ApiOnlyDomainsOptionKey]
	OptionMapRWMutex.RUnlock()
	return ParseDomainList(raw)
}

func IsApiOnlyDomain(host string) bool {
	host = NormalizeDomainForMatch(host)
	if host == "" {
		return false
	}
	for _, domain := range GetApiOnlyDomains() {
		if host == domain {
			return true
		}
	}
	return false
}

func isNumericPort(port string) bool {
	if port == "" {
		return false
	}
	for _, ch := range port {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}
