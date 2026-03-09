package spider_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mrkayhyun/goscrape/pkg/fetcher"
	"github.com/mrkayhyun/goscrape/pkg/parser"
	"github.com/mrkayhyun/goscrape/pkg/spider"
)

// newTestServer creates a simple multi-page test HTTP server.
func newTestServer() *httptest.Server {
	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<!DOCTYPE html>
<html><body>
  <h1>Home</h1>
  <a href="/page1">Page 1</a>
  <a href="/page2">Page 2</a>
</body></html>`)
	})

	mux.HandleFunc("/page1", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><body>
  <h2>Page 1</h2>
  <span class="item">Item A</span>
</body></html>`)
	})

	mux.HandleFunc("/page2", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><body>
  <h2>Page 2</h2>
  <span class="item">Item B</span>
</body></html>`)
	})

	return httptest.NewServer(mux)
}

func TestSpider_BasicCrawl(t *testing.T) {
	srv := newTestServer()
	defer srv.Close()

	cfg := spider.DefaultSpiderConfig()
	cfg.ConcurrentRequests = 2
	s := spider.New(cfg)

	var mu sync.Mutex
	var collectedItems []spider.Item

	// itemCallback extracts .item elements from a response page
	itemCallback := func(resp *fetcher.Response, req *spider.Request) ([]*spider.Request, []spider.Item, error) {
		var foundItems []spider.Item
		itemElems, _ := resp.CSS(".item")
		itemElems.Each(func(_ int, sel *parser.Selector) {
			item := spider.Item{"text": sel.AllText(), "url": req.URL}
			foundItems = append(foundItems, item)
			mu.Lock()
			collectedItems = append(collectedItems, item)
			mu.Unlock()
		})
		return nil, foundItems, nil
	}

	done := make(chan error, 1)
	go func() {
		done <- s.Start([]string{srv.URL + "/"}, func(resp *fetcher.Response, req *spider.Request) ([]*spider.Request, []spider.Item, error) {
			var requests []*spider.Request

			// Extract links and assign itemCallback to each
			links, _ := resp.CSS("a[href]")
			links.Each(func(_ int, sel *parser.Selector) {
				href := sel.Attr("href")
				if href != "" {
					absURL := srv.URL + href
					requests = append(requests, &spider.Request{URL: absURL, Callback: itemCallback})
				}
			})

			return requests, nil, nil
		})
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Start: %v", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("spider timed out")
	}

	mu.Lock()
	count := len(collectedItems)
	mu.Unlock()

	if count < 2 {
		t.Errorf("expected at least 2 items (Item A and Item B), got %d", count)
	}
}

func TestSpider_Dedup(t *testing.T) {
	var requestCount atomic.Int32

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		requestCount.Add(1)
		fmt.Fprint(w, `<html><body>home</body></html>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	cfg := spider.DefaultSpiderConfig()
	cfg.DedupRequests = true
	s := spider.New(cfg)

	// Submit the same URL multiple times
	startURLs := []string{srv.URL + "/", srv.URL + "/", srv.URL + "/"}

	done := make(chan error, 1)
	go func() {
		done <- s.Start(startURLs, func(resp *fetcher.Response, req *spider.Request) ([]*spider.Request, []spider.Item, error) {
			return nil, nil, nil
		})
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Start: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("timed out")
	}

	if requestCount.Load() != 1 {
		t.Errorf("dedup: expected 1 request, got %d", requestCount.Load())
	}
}

func TestSpider_TotalScraped(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><body>
  <span class="item">A</span>
  <span class="item">B</span>
  <span class="item">C</span>
</body></html>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	cfg := spider.DefaultSpiderConfig()
	s := spider.New(cfg)

	done := make(chan error, 1)
	go func() {
		done <- s.Start([]string{srv.URL + "/"}, func(resp *fetcher.Response, req *spider.Request) ([]*spider.Request, []spider.Item, error) {
			var items []spider.Item
			elems, _ := resp.CSS(".item")
			elems.Each(func(_ int, sel *parser.Selector) {
				items = append(items, spider.Item{"text": sel.AllText()})
			})
			return nil, items, nil
		})
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Start: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("timed out")
	}

	total := s.TotalScraped()
	if total != 3 {
		t.Errorf("expected TotalScraped=3 got %d", total)
	}
}

func TestSpider_BlockedDomain(t *testing.T) {
	var requestCount atomic.Int32

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		requestCount.Add(1)
		fmt.Fprint(w, `<html><body>ok</body></html>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	// u.Hostname() strips port, so use only the hostname part
	host := "127.0.0.1"

	cfg := spider.DefaultSpiderConfig()
	cfg.BlockedDomains = []string{host}
	s := spider.New(cfg)

	done := make(chan error, 1)
	go func() {
		done <- s.Start([]string{srv.URL + "/"}, func(resp *fetcher.Response, req *spider.Request) ([]*spider.Request, []spider.Item, error) {
			return nil, nil, nil
		})
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Start: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out")
	}

	// The initial URL is blocked, so no requests should be made
	if requestCount.Load() != 0 {
		t.Errorf("blocked domain: expected 0 requests got %d", requestCount.Load())
	}
}

func TestSpider_PauseResume(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><body>ok</body></html>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	cfg := spider.DefaultSpiderConfig()
	cfg.ConcurrentRequests = 1
	s := spider.New(cfg)

	// Test that Pause/Resume don't panic
	s.Pause()
	s.Resume()
	s.Pause()
	s.Resume()

	done := make(chan error, 1)
	go func() {
		done <- s.Start([]string{srv.URL + "/"}, func(resp *fetcher.Response, req *spider.Request) ([]*spider.Request, []spider.Item, error) {
			return nil, nil, nil
		})
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Start: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("timed out")
	}
}

func TestSpider_Stop(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(50 * time.Millisecond)
		fmt.Fprint(w, `<html><body>ok</body></html>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	cfg := spider.DefaultSpiderConfig()
	s := spider.New(cfg)

	done := make(chan error, 1)
	go func() {
		done <- s.Start([]string{srv.URL + "/"}, func(resp *fetcher.Response, req *spider.Request) ([]*spider.Request, []spider.Item, error) {
			return nil, nil, nil
		})
	}()

	// Stop immediately
	time.Sleep(10 * time.Millisecond)
	s.Stop()

	select {
	case <-done:
		// Spider stopped - success
	case <-time.After(5 * time.Second):
		t.Fatal("spider did not stop in time")
	}
}

func TestSpider_CallbackError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><body>ok</body></html>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	cfg := spider.DefaultSpiderConfig()
	s := spider.New(cfg)

	done := make(chan error, 1)
	go func() {
		done <- s.Start([]string{srv.URL + "/"}, func(resp *fetcher.Response, req *spider.Request) ([]*spider.Request, []spider.Item, error) {
			return nil, nil, fmt.Errorf("callback error")
		})
	}()

	select {
	case err := <-done:
		// Start itself should not fail even if callbacks error
		if err != nil {
			t.Fatalf("Start should not fail due to callback error: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("timed out")
	}
}

func TestSpider_DefaultConfig(t *testing.T) {
	cfg := spider.DefaultSpiderConfig()
	if cfg.ConcurrentRequests != 8 {
		t.Errorf("ConcurrentRequests: want 8 got %d", cfg.ConcurrentRequests)
	}
	if !cfg.DedupRequests {
		t.Error("DedupRequests should default to true")
	}
	if cfg.MaxRetries != 2 {
		t.Errorf("MaxRetries: want 2 got %d", cfg.MaxRetries)
	}
}
