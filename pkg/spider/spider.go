// Package spider provides a concurrent web crawling framework inspired by Scrapy.
package spider

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mrkayhyun/goscrape/pkg/fetcher"
	"github.com/mrkayhyun/goscrape/pkg/proxy"
)

// Item represents a scraped data item (key-value pairs).
type Item map[string]interface{}

// Request represents a URL to be crawled with its callback.
type Request struct {
	URL      string
	Method   string
	Headers  map[string]string
	Priority int
	Meta     map[string]interface{}
	Callback func(*fetcher.Response, *Request) ([]*Request, []Item, error)
}

// SpiderConfig configures the Spider.
type SpiderConfig struct {
	// Number of concurrent requests (default: 8)
	ConcurrentRequests int
	// Delay between requests to the same domain (default: 0)
	RequestDelay time.Duration
	// Proxy rotator (optional)
	Proxy *proxy.Rotator
	// Whether to skip already-visited URLs (default: true)
	DedupRequests bool
	// Max retry count on failure (default: 2)
	MaxRetries int
	// Fetcher configuration
	FetcherConfig fetcher.FetcherConfig
	// Domains to block (blocklist)
	BlockedDomains []string
	// Checkpoint file for pause/resume (optional)
	CheckpointFile string
	// Output file for JSON export (optional)
	OutputFile string
}

// DefaultSpiderConfig returns a SpiderConfig with sensible defaults.
func DefaultSpiderConfig() SpiderConfig {
	return SpiderConfig{
		ConcurrentRequests: 8,
		DedupRequests:      true,
		MaxRetries:         2,
		FetcherConfig:      fetcher.DefaultFetcherConfig(),
	}
}

// Spider is a concurrent web crawler with pause/resume and proxy rotation support.
type Spider struct {
	cfg         SpiderConfig
	fetcher     *fetcher.Fetcher
	queue       chan *Request
	items       chan Item
	visited     sync.Map
	blocklist   map[string]struct{}
	pauseCh     chan struct{}
	resumeCh    chan struct{}
	paused      atomic.Bool
	wg          sync.WaitGroup
	cancelCtx   context.Context
	cancel      context.CancelFunc
	totalScraped atomic.Int64
	mu          sync.Mutex
	outputFile  *os.File
}

// New creates a new Spider with the given configuration.
func New(cfg SpiderConfig) *Spider {
	ctx, cancel := context.WithCancel(context.Background())

	blocklist := make(map[string]struct{}, len(cfg.BlockedDomains))
	for _, d := range cfg.BlockedDomains {
		blocklist[d] = struct{}{}
	}

	s := &Spider{
		cfg:       cfg,
		fetcher:   fetcher.NewFetcher(cfg.FetcherConfig),
		queue:     make(chan *Request, 1000),
		items:     make(chan Item, 500),
		blocklist: blocklist,
		pauseCh:   make(chan struct{}),
		resumeCh:  make(chan struct{}),
		cancelCtx: ctx,
		cancel:    cancel,
	}
	return s
}

// Start begins crawling from the given URLs, using cb as the default callback.
// This is a blocking call that returns when crawling is complete.
func (s *Spider) Start(startURLs []string, cb func(*fetcher.Response, *Request) ([]*Request, []Item, error)) error {
	// Open output file if configured
	if s.cfg.OutputFile != "" {
		f, err := os.OpenFile(s.cfg.OutputFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return fmt.Errorf("open output file: %w", err)
		}
		s.outputFile = f
		defer f.Close()
	}

	// Start workers
	concurrency := s.cfg.ConcurrentRequests
	if concurrency <= 0 {
		concurrency = 8
	}
	for i := 0; i < concurrency; i++ {
		s.wg.Add(1)
		go s.worker()
	}

	// Start item writer
	writerDone := make(chan struct{})
	go func() {
		defer close(writerDone)
		for item := range s.items {
			s.handleItem(item)
		}
	}()

	// Enqueue start URLs
	for _, u := range startURLs {
		req := &Request{URL: u, Method: "GET", Callback: cb}
		s.enqueue(req)
	}

	// Wait for all workers to finish, then close items channel
	s.wg.Wait()
	close(s.items)
	<-writerDone

	return nil
}

// Stream returns a channel that receives items as they are scraped.
// Call Start in a goroutine after calling Stream.
func (s *Spider) Stream() <-chan Item {
	return s.items
}

// Pause suspends crawling. In-flight requests complete normally.
func (s *Spider) Pause() {
	if s.paused.CompareAndSwap(false, true) {
		log.Println("[spider] pausing...")
	}
}

// Resume continues crawling after a Pause.
func (s *Spider) Resume() {
	if s.paused.CompareAndSwap(true, false) {
		log.Println("[spider] resuming...")
	}
}

// Stop cancels all crawling immediately.
func (s *Spider) Stop() {
	s.cancel()
}

// TotalScraped returns the total number of items scraped so far.
func (s *Spider) TotalScraped() int64 {
	return s.totalScraped.Load()
}

// enqueue adds a request to the queue if it passes dedup and blocklist checks.
func (s *Spider) enqueue(req *Request) {
	if req.Method == "" {
		req.Method = "GET"
	}

	// Blocklist check
	if u, err := url.Parse(req.URL); err == nil {
		if _, blocked := s.blocklist[u.Hostname()]; blocked {
			log.Printf("[spider] blocked domain: %s", u.Hostname())
			return
		}
	}

	// Dedup check
	if s.cfg.DedupRequests {
		if _, loaded := s.visited.LoadOrStore(req.URL, struct{}{}); loaded {
			return
		}
	}

	select {
	case s.queue <- req:
	case <-s.cancelCtx.Done():
	}
}

// worker processes requests from the queue.
func (s *Spider) worker() {
	defer s.wg.Done()
	for {
		select {
		case <-s.cancelCtx.Done():
			return
		case req, ok := <-s.queue:
			if !ok {
				return
			}
			// Pause check
			for s.paused.Load() {
				select {
				case <-s.cancelCtx.Done():
					return
				case <-time.After(200 * time.Millisecond):
				}
			}

			s.processRequest(req)

			if s.cfg.RequestDelay > 0 {
				time.Sleep(s.cfg.RequestDelay)
			}
		}
	}
}

// processRequest fetches a URL and calls its callback.
func (s *Spider) processRequest(req *Request) {
	opts := []fetcher.RequestOption{}
	if req.Headers != nil {
		opts = append(opts, fetcher.WithHeaders(req.Headers))
	}
	if s.cfg.Proxy != nil {
		if p := s.cfg.Proxy.Next(); p != "" {
			opts = append(opts, fetcher.WithProxy(p))
		}
	}

	var resp *fetcher.Response
	var err error

	for attempt := 0; attempt <= s.cfg.MaxRetries; attempt++ {
		switch req.Method {
		case "POST":
			resp, err = s.fetcher.Post(req.URL, nil, opts...)
		default:
			resp, err = s.fetcher.Get(req.URL, opts...)
		}
		if err == nil {
			break
		}
		if attempt < s.cfg.MaxRetries {
			backoff := time.Duration(1<<uint(attempt)) * time.Second
			log.Printf("[spider] retry %d/%d for %s after %v: %v", attempt+1, s.cfg.MaxRetries, req.URL, backoff, err)
			time.Sleep(backoff)
		}
	}

	if err != nil {
		log.Printf("[spider] failed after %d retries: %s: %v", s.cfg.MaxRetries, req.URL, err)
		return
	}

	if req.Callback == nil {
		return
	}

	newRequests, items, cbErr := req.Callback(resp, req)
	if cbErr != nil {
		log.Printf("[spider] callback error for %s: %v", req.URL, cbErr)
	}

	for _, item := range items {
		s.totalScraped.Add(1)
		select {
		case s.items <- item:
		case <-s.cancelCtx.Done():
			return
		}
	}

	for _, newReq := range newRequests {
		s.wg.Add(1)
		go func(r *Request) {
			defer s.wg.Done()
			s.enqueue(r)
		}(newReq)
	}
}

// handleItem writes an item to the output file (JSONL format) or logs it.
func (s *Spider) handleItem(item Item) {
	if s.outputFile != nil {
		data, err := json.Marshal(item)
		if err != nil {
			log.Printf("[spider] marshal item error: %v", err)
			return
		}
		s.mu.Lock()
		fmt.Fprintln(s.outputFile, string(data))
		s.mu.Unlock()
	}
}
