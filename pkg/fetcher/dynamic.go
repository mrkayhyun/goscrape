package fetcher

import (
	"fmt"
	"time"

	"github.com/mrkayhyun/goscrape/pkg/parser"
	"github.com/playwright-community/playwright-go"
)

// DynamicFetcherConfig configures the Playwright-based fetcher.
type DynamicFetcherConfig struct {
	// Headless browser mode (default: true)
	Headless bool
	// WaitFor specifies what to wait for before extracting HTML:
	// "load", "domcontentloaded", "networkidle", "commit"
	WaitFor string
	// Timeout for page navigation (default: 30s)
	Timeout time.Duration
	// Proxy URL (optional)
	ProxyURL string
	// Extra HTTP headers
	ExtraHeaders map[string]string
	// Storage for adaptive element tracking
	Storage parser.AdaptiveStorage
	// BrowserType: "chromium", "firefox", "webkit" (default: "chromium")
	BrowserType string
}

// DefaultDynamicConfig returns a DynamicFetcherConfig with sensible defaults.
func DefaultDynamicConfig() DynamicFetcherConfig {
	return DynamicFetcherConfig{
		Headless:    true,
		WaitFor:     "networkidle",
		Timeout:     30 * time.Second,
		BrowserType: "chromium",
		Storage:     parser.NewMemoryStorage(),
	}
}

// DynamicFetcher uses Playwright for JavaScript-heavy sites.
type DynamicFetcher struct {
	cfg        DynamicFetcherConfig
	pw         *playwright.Playwright
	browser    playwright.Browser
}

// NewDynamicFetcher creates and initializes a DynamicFetcher.
// Remember to call Close() when done.
func NewDynamicFetcher(cfg DynamicFetcherConfig) (*DynamicFetcher, error) {
	pw, err := playwright.Run()
	if err != nil {
		return nil, fmt.Errorf("start playwright: %w", err)
	}

	launchOpts := playwright.BrowserTypeLaunchOptions{
		Headless: playwright.Bool(cfg.Headless),
	}
	if cfg.ProxyURL != "" {
		launchOpts.Proxy = &playwright.Proxy{Server: cfg.ProxyURL}
	}

	var browser playwright.Browser
	switch cfg.BrowserType {
	case "firefox":
		browser, err = pw.Firefox.Launch(launchOpts)
	case "webkit":
		browser, err = pw.WebKit.Launch(launchOpts)
	default:
		browser, err = pw.Chromium.Launch(launchOpts)
	}
	if err != nil {
		pw.Stop() //nolint:errcheck
		return nil, fmt.Errorf("launch browser: %w", err)
	}

	return &DynamicFetcher{cfg: cfg, pw: pw, browser: browser}, nil
}

// Get navigates to a URL and returns the rendered HTML as a Response.
func (d *DynamicFetcher) Get(rawURL string) (*Response, error) {
	ctx, err := d.browser.NewContext(playwright.BrowserNewContextOptions{
		ExtraHttpHeaders: d.cfg.ExtraHeaders,
	})
	if err != nil {
		return nil, fmt.Errorf("new browser context: %w", err)
	}
	defer ctx.Close()

	page, err := ctx.NewPage()
	if err != nil {
		return nil, fmt.Errorf("new page: %w", err)
	}
	defer page.Close()

	waitUntil := playwright.WaitUntilStateNetworkidle
	switch d.cfg.WaitFor {
	case "load":
		waitUntil = playwright.WaitUntilStateLoad
	case "domcontentloaded":
		waitUntil = playwright.WaitUntilStateDomcontentloaded
	case "commit":
		waitUntil = playwright.WaitUntilStateCommit
	}

	timeoutMs := float64(d.cfg.Timeout.Milliseconds())
	resp, err := page.Goto(rawURL, playwright.PageGotoOptions{
		WaitUntil: waitUntil,
		Timeout:   &timeoutMs,
	})
	if err != nil {
		return nil, fmt.Errorf("navigate to %s: %w", rawURL, err)
	}

	htmlContent, err := page.Content()
	if err != nil {
		return nil, fmt.Errorf("get page content: %w", err)
	}

	sel, err := parser.NewSelectorFromString(htmlContent, rawURL, d.cfg.Storage)
	if err != nil {
		return nil, fmt.Errorf("parse content: %w", err)
	}

	statusCode := 200
	if resp != nil {
		statusCode = resp.Status()
	}

	return &Response{
		Selector:   sel,
		StatusCode: statusCode,
		Body:       []byte(htmlContent),
		URL:        rawURL,
	}, nil
}

// Close shuts down the browser and Playwright.
func (d *DynamicFetcher) Close() error {
	if err := d.browser.Close(); err != nil {
		return err
	}
	return d.pw.Stop()
}

// Screenshot takes a screenshot of the given URL and saves it to path.
func (d *DynamicFetcher) Screenshot(rawURL, path string) error {
	ctx, err := d.browser.NewContext()
	if err != nil {
		return fmt.Errorf("new browser context: %w", err)
	}
	defer ctx.Close()

	page, err := ctx.NewPage()
	if err != nil {
		return err
	}
	defer page.Close()

	timeoutMs := float64(d.cfg.Timeout.Milliseconds())
	_, err = page.Goto(rawURL, playwright.PageGotoOptions{
		WaitUntil: playwright.WaitUntilStateNetworkidle,
		Timeout:   &timeoutMs,
	})
	if err != nil {
		return err
	}

	_, err = page.Screenshot(playwright.PageScreenshotOptions{
		Path:     playwright.String(path),
		FullPage: playwright.Bool(true),
	})
	return err
}
