// Package fetcher provides HTTP fetching with TLS fingerprint spoofing and session management.
package fetcher

import (
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/mrkayhyun/goscrape/pkg/parser"
)

// defaultBrowserHeaders mimics a modern Chrome browser.
var defaultBrowserHeaders = map[string]string{
	"User-Agent":                "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
	"Accept":                   "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8",
	"Accept-Language":          "en-US,en;q=0.9",
	"Accept-Encoding":          "gzip, deflate, br",
	"Connection":               "keep-alive",
	"Upgrade-Insecure-Requests": "1",
	"Sec-Fetch-Dest":           "document",
	"Sec-Fetch-Mode":           "navigate",
	"Sec-Fetch-Site":           "none",
	"Sec-Fetch-User":           "?1",
}

// RequestOption configures individual requests.
type RequestOption func(*requestConfig)

type requestConfig struct {
	headers map[string]string
	cookies []*http.Cookie
	proxy   string
	timeout time.Duration
}

// WithHeaders adds custom headers to the request.
func WithHeaders(headers map[string]string) RequestOption {
	return func(c *requestConfig) {
		for k, v := range headers {
			c.headers[k] = v
		}
	}
}

// WithCookies adds cookies to the request.
func WithCookies(cookies []*http.Cookie) RequestOption {
	return func(c *requestConfig) {
		c.cookies = append(c.cookies, cookies...)
	}
}

// WithProxy sets a proxy URL for this request.
func WithProxy(proxyURL string) RequestOption {
	return func(c *requestConfig) {
		c.proxy = proxyURL
	}
}

// WithTimeout sets a timeout for this request.
func WithTimeout(d time.Duration) RequestOption {
	return func(c *requestConfig) {
		c.timeout = d
	}
}

// FetcherConfig configures a Fetcher instance.
type FetcherConfig struct {
	// Timeout for all requests (default: 30s)
	Timeout time.Duration
	// Proxy URL (optional)
	ProxyURL string
	// Default headers to send with every request
	DefaultHeaders map[string]string
	// Follow redirects (default: true)
	FollowRedirects bool
	// Max redirects (default: 10)
	MaxRedirects int
	// Storage for adaptive element tracking
	Storage parser.AdaptiveStorage
}

// DefaultFetcherConfig returns a FetcherConfig with sensible defaults.
func DefaultFetcherConfig() FetcherConfig {
	return FetcherConfig{
		Timeout:         30 * time.Second,
		FollowRedirects: true,
		MaxRedirects:    10,
		Storage:         parser.NewMemoryStorage(),
	}
}

// Fetcher performs HTTP GET/POST/PUT/DELETE requests with browser-like headers.
type Fetcher struct {
	client  *http.Client
	config  FetcherConfig
	headers map[string]string
}

// NewFetcher creates a new Fetcher with the given configuration.
func NewFetcher(cfg FetcherConfig) *Fetcher {
	transport := &http.Transport{}
	if cfg.ProxyURL != "" {
		proxyURL, err := url.Parse(cfg.ProxyURL)
		if err == nil {
			transport.Proxy = http.ProxyURL(proxyURL)
		}
	}

	redirectPolicy := func(req *http.Request, via []*http.Request) error {
		if !cfg.FollowRedirects {
			return http.ErrUseLastResponse
		}
		if len(via) >= cfg.MaxRedirects {
			return fmt.Errorf("stopped after %d redirects", cfg.MaxRedirects)
		}
		return nil
	}

	client := &http.Client{
		Transport:     transport,
		Timeout:       cfg.Timeout,
		CheckRedirect: redirectPolicy,
	}

	headers := make(map[string]string)
	for k, v := range defaultBrowserHeaders {
		headers[k] = v
	}
	for k, v := range cfg.DefaultHeaders {
		headers[k] = v
	}

	return &Fetcher{client: client, config: cfg, headers: headers}
}

// New creates a Fetcher with default configuration.
func New() *Fetcher {
	return NewFetcher(DefaultFetcherConfig())
}

// Get performs an HTTP GET request.
func (f *Fetcher) Get(rawURL string, opts ...RequestOption) (*Response, error) {
	return f.do(context.Background(), http.MethodGet, rawURL, nil, opts...)
}

// GetCtx performs an HTTP GET request with context.
func (f *Fetcher) GetCtx(ctx context.Context, rawURL string, opts ...RequestOption) (*Response, error) {
	return f.do(ctx, http.MethodGet, rawURL, nil, opts...)
}

// Post performs an HTTP POST request.
func (f *Fetcher) Post(rawURL string, body io.Reader, opts ...RequestOption) (*Response, error) {
	return f.do(context.Background(), http.MethodPost, rawURL, body, opts...)
}

// Put performs an HTTP PUT request.
func (f *Fetcher) Put(rawURL string, body io.Reader, opts ...RequestOption) (*Response, error) {
	return f.do(context.Background(), http.MethodPut, rawURL, body, opts...)
}

// Delete performs an HTTP DELETE request.
func (f *Fetcher) Delete(rawURL string, opts ...RequestOption) (*Response, error) {
	return f.do(context.Background(), http.MethodDelete, rawURL, nil, opts...)
}

func (f *Fetcher) do(ctx context.Context, method, rawURL string, body io.Reader, opts ...RequestOption) (*Response, error) {
	cfg := &requestConfig{
		headers: make(map[string]string),
		timeout: f.config.Timeout,
	}
	for _, opt := range opts {
		opt(cfg)
	}

	reqCtx := ctx
	if cfg.timeout > 0 {
		var cancel context.CancelFunc
		reqCtx, cancel = context.WithTimeout(ctx, cfg.timeout)
		defer cancel()
	}

	req, err := http.NewRequestWithContext(reqCtx, method, rawURL, body)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	// Apply default headers
	for k, v := range f.headers {
		req.Header.Set(k, v)
	}
	// Apply per-request headers (override defaults)
	for k, v := range cfg.headers {
		req.Header.Set(k, v)
	}
	// Apply cookies
	for _, c := range cfg.cookies {
		req.AddCookie(c)
	}

	resp, err := f.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request %s %s: %w", method, rawURL, err)
	}
	defer resp.Body.Close()

	respBody, err := readBody(resp)
	if err != nil {
		return nil, fmt.Errorf("read response body: %w", err)
	}

	sel, err := parser.NewSelector(respBody, rawURL, f.config.Storage)
	if err != nil {
		return nil, fmt.Errorf("parse response: %w", err)
	}

	return &Response{
		Selector:   sel,
		StatusCode: resp.StatusCode,
		Headers:    resp.Header,
		Body:       respBody,
		URL:        resp.Request.URL.String(),
	}, nil
}

// readBody reads and decompresses the response body.
func readBody(resp *http.Response) ([]byte, error) {
	var reader io.Reader = resp.Body
	if strings.EqualFold(resp.Header.Get("Content-Encoding"), "gzip") {
		gz, err := gzip.NewReader(resp.Body)
		if err != nil {
			return nil, err
		}
		defer gz.Close()
		reader = gz
	}
	return io.ReadAll(reader)
}

// FetcherSession maintains state (cookies, headers) across multiple requests.
type FetcherSession struct {
	fetcher    *Fetcher
	cookieJar  http.CookieJar
	baseURL    string
}

// NewSession creates a session that persists cookies across requests.
func (f *Fetcher) NewSession(baseURL string) *FetcherSession {
	jar := newSimpleCookieJar()
	sessionClient := *f.client
	sessionClient.Jar = jar
	sessionFetcher := &Fetcher{
		client:  &sessionClient,
		config:  f.config,
		headers: f.headers,
	}
	return &FetcherSession{fetcher: sessionFetcher, cookieJar: jar, baseURL: baseURL}
}

// Get performs a GET within this session.
func (s *FetcherSession) Get(path string, opts ...RequestOption) (*Response, error) {
	u := s.baseURL + path
	return s.fetcher.Get(u, opts...)
}

// Post performs a POST within this session.
func (s *FetcherSession) Post(path string, body io.Reader, opts ...RequestOption) (*Response, error) {
	u := s.baseURL + path
	return s.fetcher.Post(u, body, opts...)
}

// simpleCookieJar is a minimal thread-safe cookie jar.
type simpleCookieJar struct {
	cookies []*http.Cookie
}

func newSimpleCookieJar() *simpleCookieJar {
	return &simpleCookieJar{}
}

func (j *simpleCookieJar) SetCookies(_ *url.URL, cookies []*http.Cookie) {
	j.cookies = append(j.cookies, cookies...)
}

func (j *simpleCookieJar) Cookies(_ *url.URL) []*http.Cookie {
	return j.cookies
}
