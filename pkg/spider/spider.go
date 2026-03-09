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
	cfg          SpiderConfig
	fetcher      *fetcher.Fetcher
	queue        chan *Request
	items        chan Item
	visited      sync.Map
	blocklist    map[string]struct{}
	paused       atomic.Bool
	workerWg     sync.WaitGroup // tracks running worker goroutines
	pendingWork  sync.WaitGroup // tracks requests in-queue + in-flight
	cancelCtx    context.Context
	cancel       context.CancelFunc
	totalScraped atomic.Int64
	mu           sync.Mutex
	outputFile   *os.File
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
		cancelCtx: ctx,
		cancel:    cancel,
	}
	return s
}

// Start begins crawling from the given URLs, using cb as the default callback.
// This is a blocking call that returns when crawling is complete or Stop() is called.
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
		s.workerWg.Add(1)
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

	// Add an anchor to pendingWork so the monitor doesn't fire before start URLs are enqueued.
	s.pendingWork.Add(1)

	// Monitor: when all pending work is done, cancel context to stop workers
	go func() {
		s.pendingWork.Wait()
		s.cancel()
	}()

	// Enqueue start URLs. Each is pre-counted in pendingWork before sending.
	for _, u := range startURLs {
		req := &Request{URL: u, Method: "GET", Callback: cb}
		s.pendingWork.Add(1)
		s.enqueueInternal(req)
	}

	// Release the anchor: now the monitor can fire when work reaches 0
	s.pendingWork.Done()

	// Wait for all workers to finish (they exit when context is cancelled)
	s.workerWg.Wait()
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

// enqueueInternal sends a pre-counted request to the queue (or discards it).
// Caller MUST have called pendingWork.Add(1) before calling this.
// This function calls pendingWork.Done() if the request is rejected or dropped.
func (s *Spider) enqueueInternal(req *Request) {
	if req.Method == "" {
		req.Method = "GET"
	}

	// Blocklist check
	if u, err := url.Parse(req.URL); err == nil {
		if _, blocked := s.blocklist[u.Hostname()]; blocked {
			log.Printf("[spider] blocked domain: %s", u.Hostname())
			s.pendingWork.Done()
			return
		}
	}

	// Dedup check
	if s.cfg.DedupRequests {
		if _, loaded := s.visited.LoadOrStore(req.URL, struct{}{}); loaded {
			s.pendingWork.Done()
			return
		}
	}

	select {
	case s.queue <- req:
		// Request accepted into queue; pendingWork remains incremented
	case <-s.cancelCtx.Done():
		s.pendingWork.Done()
	}
}

// worker processes requests from the queue.
func (s *Spider) worker() {
	defer s.workerWg.Done()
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
					s.pendingWork.Done()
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
// It decrements pendingWork when done (matching the Add(1) done before enqueue).
func (s *Spider) processRequest(req *Request) {
	// Pre-add for all new requests BEFORE decrementing current, to prevent
	// pendingWork from reaching 0 prematurely.
	// We don't know new requests yet, so defer Done until after callback.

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
		s.pendingWork.Done()
		return
	}

	var newRequests []*Request
	var items []Item

	if req.Callback != nil {
		var cbErr error
		newRequests, items, cbErr = req.Callback(resp, req)
		if cbErr != nil {
			log.Printf("[spider] callback error for %s: %v", req.URL, cbErr)
		}
	}

	for _, item := range items {
		s.totalScraped.Add(1)
		select {
		case s.items <- item:
		case <-s.cancelCtx.Done():
			s.pendingWork.Done()
			return
		}
	}

	// Add to pendingWork for each new request BEFORE decrementing current.
	// This ensures pendingWork never transiently hits 0 before new work is counted.
	for range newRequests {
		s.pendingWork.Add(1)
	}
	s.pendingWork.Done() // done with current request

	for _, newReq := range newRequests {
		go s.enqueueInternal(newReq)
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
