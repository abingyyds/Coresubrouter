package service

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/dto"
	"github.com/abingyyds/Coresubrouter/setting/system_setting"

	"golang.org/x/net/proxy"
)

var (
	httpClient       *http.Client
	streamHttpClient *http.Client
	proxyClientLock  sync.Mutex
	proxyClients     = make(map[string]*http.Client)
)

// ssrfRoundTripper validates every outbound URL before it reaches an upstream
// HTTP server. A number of channel adaptors call client.Do directly, so placing
// the guard on the shared transport closes those bypasses as well as the normal
// relay path.
type ssrfRoundTripper struct {
	base http.RoundTripper
}

func (t *ssrfRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if req == nil || req.URL == nil {
		return nil, fmt.Errorf("outbound request URL is missing")
	}
	if err := ValidateOutboundURL(req.URL.String()); err != nil {
		return nil, err
	}
	// When an HTTP proxy is configured, the transport's dialer only sees the
	// proxy address. Resolve and validate the actual target as well so the proxy
	// cannot be used to reach a private host.
	if transport, ok := t.base.(*http.Transport); ok && transport.Proxy != nil {
		proxyURL, err := transport.Proxy(req)
		if err != nil {
			return nil, err
		}
		if proxyURL != nil {
			port := req.URL.Port()
			if port == "" {
				if req.URL.Scheme == "https" || req.URL.Scheme == "wss" {
					port = "443"
				} else {
					port = "80"
				}
			}
			if err := validateDialAddress(net.JoinHostPort(req.URL.Hostname(), port)); err != nil {
				return nil, err
			}
		}
	}
	return t.base.RoundTrip(req)
}

func (t *ssrfRoundTripper) CloseIdleConnections() {
	if closer, ok := t.base.(interface{ CloseIdleConnections() }); ok {
		closer.CloseIdleConnections()
	}
}

// ValidateOutboundURL applies the configured SSRF policy to an upstream URL.
// Operators that intentionally proxy private infrastructure can opt in via
// fetch_setting.allow_private_ip; the default remains deny.
func ValidateOutboundURL(rawURL string) error {
	fetchSetting := system_setting.GetFetchSetting()
	// WebSocket upstreams use the same host/port trust boundary as HTTP(S).
	if parsed, err := url.Parse(rawURL); err == nil {
		switch strings.ToLower(parsed.Scheme) {
		case "ws":
			parsed.Scheme = "http"
			rawURL = parsed.String()
		case "wss":
			parsed.Scheme = "https"
			rawURL = parsed.String()
		}
	}
	if fetchSetting.EnableSSRFProtection && !fetchSetting.AllowPrivateIp {
		if parsed, err := url.Parse(rawURL); err == nil {
			host := strings.ToLower(strings.TrimSuffix(parsed.Hostname(), "."))
			if host == "localhost" || strings.HasSuffix(host, ".localhost") || host == "ip6-localhost" {
				return fmt.Errorf("outbound request rejected: local hostname is not allowed: %s", host)
			}
		}
	}
	if err := common.ValidateURLWithFetchSetting(rawURL, fetchSetting.EnableSSRFProtection, fetchSetting.AllowPrivateIp, fetchSetting.DomainFilterMode, fetchSetting.IpFilterMode, fetchSetting.DomainList, fetchSetting.IpList, fetchSetting.AllowedPorts, fetchSetting.ApplyIPFilterForDomain); err != nil {
		return fmt.Errorf("outbound request rejected: %w", err)
	}
	return nil
}

func validateDialAddress(addr string) error {
	fetchSetting := system_setting.GetFetchSetting()
	if !fetchSetting.EnableSSRFProtection || fetchSetting.AllowPrivateIp {
		return nil
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	host = strings.Trim(host, "[]")
	if ip := net.ParseIP(host); ip != nil {
		if common.IsPrivateIP(ip) {
			return fmt.Errorf("private upstream address is not allowed: %s", host)
		}
		return nil
	}
	// Resolve at connection establishment to close DNS-to-private-IP bypasses
	// without forcing a DNS lookup for every reused HTTP request.
	ips, err := net.LookupIP(host)
	if err != nil {
		return nil
	}
	for _, ip := range ips {
		if common.IsPrivateIP(ip) {
			return fmt.Errorf("upstream host resolves to private address: %s", ip.String())
		}
	}
	return nil
}

func validatedDialContext(dial func(context.Context, string, string) (net.Conn, error)) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		if err := validateDialAddress(addr); err != nil {
			return nil, err
		}
		return dial(ctx, network, addr)
	}
}

func wrapTransport(transport *http.Transport) http.RoundTripper {
	return &ssrfRoundTripper{base: transport}
}

func getUpstreamResponseHeaderTimeout(isStream bool) time.Duration {
	timeoutSeconds := common.NonStreamRelayResponseHeaderTimeout
	if isStream {
		timeoutSeconds = common.StreamRelayResponseHeaderTimeout
	}
	if timeoutSeconds > 0 {
		return time.Duration(timeoutSeconds) * time.Second
	}
	if common.RelayTimeout > 0 {
		return time.Duration(common.RelayTimeout) * time.Second
	}
	return 0
}

func newBaseTransport(isStream bool) *http.Transport {
	headerTimeout := getUpstreamResponseHeaderTimeout(isStream)
	dialer := &net.Dialer{}
	transport := &http.Transport{
		MaxIdleConns:        common.RelayMaxIdleConns,
		MaxIdleConnsPerHost: common.RelayMaxIdleConnsPerHost,
		IdleConnTimeout:     time.Duration(common.RelayIdleConnTimeout) * time.Second,
		ForceAttemptHTTP2:   true,
		Proxy:               http.ProxyFromEnvironment, // Support HTTP_PROXY, HTTPS_PROXY, NO_PROXY env vars
	}
	if headerTimeout > 0 {
		dialer.Timeout = headerTimeout
		transport.TLSHandshakeTimeout = headerTimeout
		transport.ResponseHeaderTimeout = headerTimeout
	}
	transport.DialContext = validatedDialContext(dialer.DialContext)
	if common.TLSInsecureSkipVerify {
		transport.TLSClientConfig = common.InsecureTLSConfig
	}
	return transport
}

func newPolicyRoundTripper(
	isStream bool,
	policy HTTPTransportPolicy,
	configure func(*http.Transport) error,
) (http.RoundTripper, error) {
	shardCount := policy.Shards
	if shardCount < 1 {
		shardCount = 1
	}
	shards := make([]http.RoundTripper, shardCount)
	for i := 0; i < shardCount; i++ {
		transport := newBaseTransport(isStream)
		if configure != nil {
			if err := configure(transport); err != nil {
				return nil, err
			}
		}
		applyHTTPTransportPolicy(transport, policy)
		if shardCount > 1 {
			transport.MaxIdleConns = max(1, transport.MaxIdleConns/shardCount)
			transport.MaxIdleConnsPerHost = max(1, transport.MaxIdleConnsPerHost/shardCount)
		}
		shards[i] = wrapTransport(transport)
	}
	if len(shards) == 1 {
		return shards[0], nil
	}
	return newShardedRoundTripper(policy, shards), nil
}

func newHTTPClientWithPolicy(
	isStream bool,
	policy HTTPTransportPolicy,
	configure func(*http.Transport) error,
) (*http.Client, error) {
	roundTripper, err := newPolicyRoundTripper(isStream, policy, configure)
	if err != nil {
		return nil, err
	}
	client := &http.Client{
		Transport:     roundTripper,
		CheckRedirect: checkRedirect,
	}
	if common.RelayTimeout != 0 {
		client.Timeout = time.Duration(common.RelayTimeout) * time.Second
	}
	return client, nil
}

func NewDownloadHTTPClient(timeout time.Duration) (*http.Client, error) {
	transport := newBaseTransport(false)
	if proxyURL := common.DownloadProxyURL; proxyURL != "" {
		parsedURL, err := url.Parse(proxyURL)
		if err != nil {
			return nil, err
		}
		switch parsedURL.Scheme {
		case "http", "https":
			transport.Proxy = http.ProxyURL(parsedURL)
		case "socks5", "socks5h":
			var auth *proxy.Auth
			if parsedURL.User != nil {
				auth = &proxy.Auth{User: parsedURL.User.Username()}
				if password, ok := parsedURL.User.Password(); ok {
					auth.Password = password
				}
			}
			dialer, err := proxy.SOCKS5("tcp", parsedURL.Host, auth, proxy.Direct)
			if err != nil {
				return nil, err
			}
			transport.Proxy = nil
			transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
				if err := validateDialAddress(addr); err != nil {
					return nil, err
				}
				return dialer.Dial(network, addr)
			}
		default:
			return nil, fmt.Errorf("unsupported proxy scheme: %s, must be http, https, socks5 or socks5h", parsedURL.Scheme)
		}
	}
	return &http.Client{
		Transport:     wrapTransport(transport),
		Timeout:       timeout,
		CheckRedirect: checkRedirect,
	}, nil
}

func checkRedirect(req *http.Request, via []*http.Request) error {
	fetchSetting := system_setting.GetFetchSetting()
	urlStr := req.URL.String()
	if err := common.ValidateURLWithFetchSetting(urlStr, fetchSetting.EnableSSRFProtection, fetchSetting.AllowPrivateIp, fetchSetting.DomainFilterMode, fetchSetting.IpFilterMode, fetchSetting.DomainList, fetchSetting.IpList, fetchSetting.AllowedPorts, fetchSetting.ApplyIPFilterForDomain); err != nil {
		return fmt.Errorf("redirect to %s blocked: %v", urlStr, err)
	}
	if len(via) >= 10 {
		return fmt.Errorf("stopped after 10 redirects")
	}
	return nil
}

func newHTTPClient(isStream bool) *http.Client {
	client, err := newHTTPClientWithPolicy(isStream, defaultHTTPTransportPolicy(), nil)
	if err != nil {
		common.SysError("create default HTTP client: " + err.Error())
		return &http.Client{CheckRedirect: checkRedirect}
	}
	return client
}

func InitHttpClient() {
	httpClient = newHTTPClient(false)
	streamHttpClient = newHTTPClient(true)
}

func GetHttpClient() *http.Client {
	return httpClient
}

func GetStreamHttpClient() *http.Client {
	if streamHttpClient != nil {
		return streamHttpClient
	}
	return httpClient
}

// GetHttpClientWithProxy returns the default client or a proxy-enabled one when proxyURL is provided.
func GetHttpClientWithProxy(proxyURL string) (*http.Client, error) {
	return GetHttpClientWithProxyMode(proxyURL, false)
}

func getProxyClientCacheKey(proxyURL string, isStream bool, policy HTTPTransportPolicy) string {
	mode := "nonstream"
	if isStream {
		mode = "stream"
	}
	return strings.TrimSpace(proxyURL) + "|" + mode + "|" + policy.cacheKeyPart()
}

func GetHttpClientWithProxyMode(proxyURL string, isStream bool) (*http.Client, error) {
	return GetHttpClientWithProxyModeSettings(proxyURL, isStream, dto.ChannelSettings{})
}

func GetHttpClientWithProxySettings(proxyURL string, settings dto.ChannelSettings) (*http.Client, error) {
	return GetHttpClientWithProxyModeSettings(proxyURL, false, settings)
}

func GetHttpClientWithProxyModeSettings(proxyURL string, isStream bool, settings dto.ChannelSettings) (*http.Client, error) {
	policy := NormalizeHTTPTransportPolicy(settings)
	trimmedProxyURL := strings.TrimSpace(proxyURL)
	if trimmedProxyURL == "" && policy == defaultHTTPTransportPolicy() {
		if isStream {
			return GetStreamHttpClient(), nil
		}
		return GetHttpClient(), nil
	}
	return newProxyHTTPClientWithPolicy(trimmedProxyURL, isStream, policy)
}

// ResetProxyClientCache 清空代理客户端缓存，确保下次使用时重新初始化
func ResetProxyClientCache() {
	proxyClientLock.Lock()
	defer proxyClientLock.Unlock()
	for _, client := range proxyClients {
		if closer, ok := client.Transport.(interface{ CloseIdleConnections() }); ok {
			closer.CloseIdleConnections()
		}
	}
	proxyClients = make(map[string]*http.Client)
}

// NewProxyHttpClient 创建支持代理的 HTTP 客户端
func NewProxyHttpClient(proxyURL string, mode ...bool) (*http.Client, error) {
	isStream := len(mode) > 0 && mode[0]
	return GetHttpClientWithProxyModeSettings(proxyURL, isStream, dto.ChannelSettings{})
}

func newProxyHTTPClientWithPolicy(proxyURL string, isStream bool, policy HTTPTransportPolicy) (*http.Client, error) {
	cacheKey := getProxyClientCacheKey(proxyURL, isStream, policy)

	proxyClientLock.Lock()
	if client, ok := proxyClients[cacheKey]; ok {
		proxyClientLock.Unlock()
		return client, nil
	}
	proxyClientLock.Unlock()

	var configure func(*http.Transport) error
	if proxyURL != "" {
		parsedURL, err := url.Parse(proxyURL)
		if err != nil {
			return nil, err
		}

		switch parsedURL.Scheme {
		case "http", "https":
			configure = func(transport *http.Transport) error {
				transport.Proxy = http.ProxyURL(parsedURL)
				return nil
			}
		case "socks5", "socks5h":
			var auth *proxy.Auth
			if parsedURL.User != nil {
				auth = &proxy.Auth{User: parsedURL.User.Username()}
				if password, ok := parsedURL.User.Password(); ok {
					auth.Password = password
				}
			}
			dialer, err := proxy.SOCKS5("tcp", parsedURL.Host, auth, proxy.Direct)
			if err != nil {
				return nil, err
			}
			configure = func(transport *http.Transport) error {
				transport.Proxy = nil
				transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
					if err := validateDialAddress(addr); err != nil {
						return nil, err
					}
					return dialer.Dial(network, addr)
				}
				return nil
			}
		default:
			return nil, fmt.Errorf("unsupported proxy scheme: %s, must be http, https, socks5 or socks5h", parsedURL.Scheme)
		}
	}

	client, err := newHTTPClientWithPolicy(isStream, policy, configure)
	if err != nil {
		return nil, err
	}
	proxyClientLock.Lock()
	if existing, ok := proxyClients[cacheKey]; ok {
		proxyClientLock.Unlock()
		client.CloseIdleConnections()
		return existing, nil
	}
	proxyClients[cacheKey] = client
	proxyClientLock.Unlock()
	return client, nil
}
