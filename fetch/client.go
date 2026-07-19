package fetch

import (
	"context"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"strings"
	"time"

	fhttp "github.com/bogdanfinn/fhttp"
	tls_client "github.com/bogdanfinn/tls-client"
	"github.com/bogdanfinn/tls-client/profiles"
)

// Fetcher 抓取器接口
type Fetcher interface {
	Get(ctx context.Context, url string) (*fhttp.Response, error)
}

// ClientConfig HTTP 客户端配置
type ClientConfig struct {
	UserAgent       string
	ExtraHeaders    map[string]string
	Timeout         time.Duration
	MaxRedirects    int
	ProxyURL        string        // 显式代理地址，优先级最高
	UseSystemProxy  bool          // 是否自动使用系统代理（环境变量 HTTP_PROXY/HTTPS_PROXY）
	MaxRetries      int           // 最大重试次数，默认 3
	RetryBackoffMin time.Duration // 重试最小退避，默认 1s
	RetryBackoffMax time.Duration // 重试最大退避，默认 5s
}

// Client HTTP 客户端封装
type Client struct {
	httpClient tls_client.HttpClient
	userAgent  string
	extraHdrs  map[string]string
	maxRetries int
	backoffMin time.Duration
	backoffMax time.Duration
}

// Chrome on Windows 的完整请求头集合（按 Chrome 实际发送顺序）
var chromeHeaders = [][2]string{
	{"sec-ch-ua", `"Not-A.Brand";v="99", "Chromium";v="131", "Google Chrome";v="131"`},
	{"sec-ch-ua-mobile", "?0"},
	{"sec-ch-ua-platform", `"Windows"`},
	{"upgrade-insecure-requests", "1"},
	{"accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8,application/signed-exchange;v=b3;q=0.7"},
	{"sec-fetch-site", "none"},
	{"sec-fetch-mode", "navigate"},
	{"sec-fetch-user", "?1"},
	{"sec-fetch-dest", "document"},
	{"accept-language", "en-US,en;q=0.9,zh-CN;q=0.8,zh;q=0.7"},
	{"cache-control", "max-age=0"},
	{"priority", "u=0, i"},
}

// DefaultBackoff 默认退避策略
func DefaultBackoff(retry int) time.Duration {
	jitter := time.Duration(rand.Int63n(int64(500 * time.Millisecond)))
	base := time.Duration(1<<uint(retry)) * time.Second
	if base > 5*time.Second {
		base = 5 * time.Second
	}
	return base + jitter
}

// resolveProxy 解析代理地址
// 优先级：显式 ProxyURL > 系统代理 > 无代理
func resolveProxy(proxyURL string, useSystemProxy bool) (string, error) {
	if proxyURL != "" {
		return proxyURL, nil
	}
	if useSystemProxy {
		// 1. 先检查环境变量 (HTTP_PROXY / HTTPS_PROXY / NO_PROXY)
		req := &http.Request{URL: &url.URL{Scheme: "https", Host: "example.com"}}
		if proxy, err := http.ProxyFromEnvironment(req); err == nil && proxy != nil {
			return proxy.String(), nil
		}
		// 2. 尝试读取系统代理配置（Windows 注册表等）
		if sysProxy := readSystemProxy(); sysProxy != "" {
			return sysProxy, nil
		}
	}
	return "", nil
}

// NewClient 创建 HTTP 客户端（带 TLS 指纹伪装）
func NewClient(cfg ClientConfig) (*Client, error) {
	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = 15 * time.Second
	}

	maxRetries := cfg.MaxRetries
	if maxRetries == 0 {
		maxRetries = 3
	}
	backoffMin := cfg.RetryBackoffMin
	if backoffMin == 0 {
		backoffMin = 1 * time.Second
	}
	backoffMax := cfg.RetryBackoffMax
	if backoffMax == 0 {
		backoffMax = 5 * time.Second
	}

	proxyForTLS, err := resolveProxy(cfg.ProxyURL, cfg.UseSystemProxy)
	if err != nil {
		return nil, fmt.Errorf("resolve proxy: %w", err)
	}

	// 构建 tls-client 选项
	options := []tls_client.HttpClientOption{
		tls_client.WithClientProfile(profiles.Chrome_131),
		tls_client.WithTimeoutSeconds(int(timeout.Seconds())),
		tls_client.WithForceHttp1(), // HTTP/1.1 避免 HTTP/2 连接挂死，且指纹更简单
	}

	// 重定向控制
	if cfg.MaxRedirects > 0 {
		maxRedirects := cfg.MaxRedirects
		options = append(options, tls_client.WithCustomRedirectFunc(
			func(req *fhttp.Request, via []*fhttp.Request) error {
				if len(via) >= maxRedirects {
					return fmt.Errorf("stopped after %d redirects", maxRedirects)
				}
				return nil
			},
		))
	} else {
		options = append(options, tls_client.WithNotFollowRedirects())
	}

	if proxyForTLS != "" {
		options = append(options, tls_client.WithProxyUrl(proxyForTLS))
	}

	httpClient, err := tls_client.NewHttpClient(tls_client.NewNoopLogger(), options...)
	if err != nil {
		return nil, fmt.Errorf("create tls http client: %w", err)
	}

	return &Client{
		httpClient: httpClient,
		userAgent:  cfg.UserAgent,
		extraHdrs:  cfg.ExtraHeaders,
		maxRetries: maxRetries,
		backoffMin: backoffMin,
		backoffMax: backoffMax,
	}, nil
}

// setChromeHeaders 设置完整的 Chrome 请求头
func setChromeHeaders(header fhttp.Header, userAgent string, extraHdrs map[string]string) {
	for _, h := range chromeHeaders {
		if h[0] == "user-agent" && userAgent != "" {
			continue // userAgent 单独设置
		}
		header.Set(h[0], h[1])
	}

	if userAgent != "" {
		header.Set("user-agent", userAgent)
	}

	for k, v := range extraHdrs {
		header.Set(k, v)
	}
}

// Get 发起 GET 请求（带重试）
func (c *Client) Get(ctx context.Context, rawURL string) (*fhttp.Response, error) {
	var lastErr error

	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			backoff := DefaultBackoff(attempt)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff):
			}
		}

		req, err := fhttp.NewRequestWithContext(ctx, fhttp.MethodGet, rawURL, nil)
		if err != nil {
			return nil, fmt.Errorf("create request: %w", err)
		}

		setChromeHeaders(req.Header, c.userAgent, c.extraHdrs)

		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("HTTP GET %s: %w", rawURL, err)
			if ctx.Err() != nil {
				return nil, lastErr
			}
			continue
		}

		// 可重试的 HTTP 状态码：429、503、502
		if resp.StatusCode == 429 || resp.StatusCode == 503 || resp.StatusCode == 502 {
			resp.Body.Close()
			lastErr = fmt.Errorf("HTTP %d for %s (attempt %d)", resp.StatusCode, rawURL, attempt+1)
			if attempt < c.maxRetries {
				continue
			}
			return nil, lastErr
		}

		return resp, nil
	}

	return nil, lastErr
}

// GetBytes 下载内容为字节流（用于 PDF 等）
func (c *Client) GetBytes(ctx context.Context, rawURL string) ([]byte, error) {
	resp, err := c.Get(ctx, rawURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d for %s", resp.StatusCode, rawURL)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}
	return body, nil
}

// ReadBodyWithLimit 读取响应体，限制大小
func ReadBodyWithLimit(body io.Reader, maxBytes int64) ([]byte, error) {
	limited := io.LimitReader(body, maxBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if maxBytes > 0 && int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("response body too large: %d bytes (limit %d)", len(data), maxBytes)
	}
	return data, nil
}

// IsHTMLContentType 检查是否为 HTML 内容类型
func IsHTMLContentType(ct string) bool {
	ct = strings.ToLower(strings.SplitN(ct, ";", 2)[0])
	return strings.Contains(ct, "text/html") || strings.Contains(ct, "application/xhtml")
}
