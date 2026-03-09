package fetcher_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mrkayhyun/goscrape/pkg/fetcher"
)

// testServer creates a minimal HTTP test server with several endpoints.
func testServer() *httptest.Server {
	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<!DOCTYPE html>
<html><head><title>Test</title></head>
<body>
  <h1 id="heading">Hello</h1>
  <p class="content">World</p>
  <a href="/page2">Next</a>
</body></html>`)
	})

	mux.HandleFunc("/page2", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<html><body><h2>Page 2</h2></body></html>`)
	})

	mux.HandleFunc("/echo-headers", func(w http.ResponseWriter, r *http.Request) {
		ua := r.Header.Get("User-Agent")
		fmt.Fprintf(w, `<html><body><span id="ua">%s</span></body></html>`, ua)
	})

	mux.HandleFunc("/post", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		fmt.Fprint(w, `<html><body><p>post ok</p></body></html>`)
	})

	mux.HandleFunc("/status/404", func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})

	mux.HandleFunc("/redirect", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/", http.StatusFound)
	})

	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(500 * time.Millisecond)
		fmt.Fprint(w, `<html><body>slow</body></html>`)
	})

	return httptest.NewServer(mux)
}

func TestFetcher_Get_Basic(t *testing.T) {
	srv := testServer()
	defer srv.Close()

	f := fetcher.New()
	resp, err := f.Get(srv.URL + "/")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("want 200 got %d", resp.StatusCode)
	}

	elems, err := resp.CSS("h1#heading")
	if err != nil {
		t.Fatalf("CSS: %v", err)
	}
	if elems.Len() == 0 {
		t.Fatal("expected h1#heading")
	}
	if elems.First().Text() != "Hello" {
		t.Errorf("want 'Hello' got %q", elems.First().Text())
	}
}

func TestFetcher_Get_Title(t *testing.T) {
	srv := testServer()
	defer srv.Close()

	f := fetcher.New()
	resp, err := f.Get(srv.URL + "/")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}

	elems, _ := resp.CSS("title")
	if elems.Len() == 0 {
		t.Fatal("no title element")
	}
	if elems.First().Text() != "Test" {
		t.Errorf("want 'Test' got %q", elems.First().Text())
	}
}

func TestFetcher_Post(t *testing.T) {
	srv := testServer()
	defer srv.Close()

	f := fetcher.New()
	resp, err := f.Post(srv.URL+"/post", strings.NewReader("body=data"))
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("want 200 got %d", resp.StatusCode)
	}
}

func TestFetcher_StatusCode(t *testing.T) {
	srv := testServer()
	defer srv.Close()

	f := fetcher.New()
	resp, err := f.Get(srv.URL + "/status/404")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("want 404 got %d", resp.StatusCode)
	}
}

func TestFetcher_Redirect(t *testing.T) {
	srv := testServer()
	defer srv.Close()

	f := fetcher.New()
	resp, err := f.Get(srv.URL + "/redirect")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	// After redirect, should land on / with 200
	if resp.StatusCode != http.StatusOK {
		t.Errorf("want 200 after redirect got %d", resp.StatusCode)
	}
}

func TestFetcher_WithHeaders(t *testing.T) {
	srv := testServer()
	defer srv.Close()

	f := fetcher.New()
	resp, err := f.Get(srv.URL+"/echo-headers",
		fetcher.WithHeaders(map[string]string{"User-Agent": "TestBot/1.0"}),
	)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}

	elems, _ := resp.CSS("span#ua")
	if elems.Len() == 0 {
		t.Fatal("no #ua element")
	}
	if elems.First().Text() != "TestBot/1.0" {
		t.Errorf("want 'TestBot/1.0' got %q", elems.First().Text())
	}
}

func TestFetcher_WithTimeout(t *testing.T) {
	srv := testServer()
	defer srv.Close()

	f := fetcher.New()
	_, err := f.Get(srv.URL+"/slow", fetcher.WithTimeout(100*time.Millisecond))
	if err == nil {
		t.Fatal("expected timeout error for slow endpoint")
	}
}

func TestFetcher_URL(t *testing.T) {
	srv := testServer()
	defer srv.Close()

	f := fetcher.New()
	resp, err := f.Get(srv.URL + "/")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if resp.URL == "" {
		t.Error("expected non-empty URL in response")
	}
}

func TestFetcher_Body(t *testing.T) {
	srv := testServer()
	defer srv.Close()

	f := fetcher.New()
	resp, err := f.Get(srv.URL + "/")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(resp.Body) == 0 {
		t.Error("expected non-empty response body")
	}
}

func TestFetcher_WithCookies(t *testing.T) {
	srv := testServer()
	defer srv.Close()

	f := fetcher.New()
	cookies := []*http.Cookie{{Name: "session", Value: "abc123"}}
	resp, err := f.Get(srv.URL+"/", fetcher.WithCookies(cookies))
	if err != nil {
		t.Fatalf("Get with cookies: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("want 200 got %d", resp.StatusCode)
	}
}

func TestFetcher_DefaultHeaders(t *testing.T) {
	srv := testServer()
	defer srv.Close()

	cfg := fetcher.DefaultFetcherConfig()
	cfg.DefaultHeaders = map[string]string{"X-Custom": "test-value"}
	f := fetcher.NewFetcher(cfg)

	// Just verify the request succeeds - headers are applied
	resp, err := f.Get(srv.URL + "/")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("want 200 got %d", resp.StatusCode)
	}
}

func TestFetcher_InvalidURL(t *testing.T) {
	f := fetcher.New()
	_, err := f.Get("not-a-valid-url://??##")
	if err == nil {
		t.Fatal("expected error for invalid URL")
	}
}

func TestFetcher_Delete(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/resource", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `<html><body>deleted</body></html>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	f := fetcher.New()
	resp, err := f.Delete(srv.URL + "/resource")
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("want 200 got %d", resp.StatusCode)
	}
}

func TestFetcher_Put(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/resource", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		fmt.Fprint(w, `<html><body>updated</body></html>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	f := fetcher.New()
	resp, err := f.Put(srv.URL+"/resource", strings.NewReader("data"))
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("want 200 got %d", resp.StatusCode)
	}
}

func TestFetcherSession_Get(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><body>home</body></html>`)
	})
	mux.HandleFunc("/profile", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><body>profile</body></html>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	f := fetcher.New()
	session := f.NewSession(srv.URL)

	resp, err := session.Get("/")
	if err != nil {
		t.Fatalf("Session.Get: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("want 200 got %d", resp.StatusCode)
	}
}

func TestFetcherConfig_NoFollowRedirects(t *testing.T) {
	srv := testServer()
	defer srv.Close()

	cfg := fetcher.DefaultFetcherConfig()
	cfg.FollowRedirects = false
	f := fetcher.NewFetcher(cfg)

	resp, err := f.Get(srv.URL + "/redirect")
	// When not following redirects, Go returns ErrUseLastResponse which is NOT an error
	// The response will be the redirect response (302)
	if err != nil {
		t.Fatalf("Get without redirects: %v", err)
	}
	if resp.StatusCode != http.StatusFound {
		t.Errorf("want 302 redirect got %d", resp.StatusCode)
	}
}

func TestResponse_Headers(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Custom-Header", "test-value")
		fmt.Fprint(w, `<html><body>ok</body></html>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	f := fetcher.New()
	resp, err := f.Get(srv.URL + "/")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if resp.Headers.Get("X-Custom-Header") != "test-value" {
		t.Errorf("want 'test-value' got %q", resp.Headers.Get("X-Custom-Header"))
	}
}
