// Example: concurrent crawling with the Spider.
package main

import (
	"fmt"
	"log"

	"github.com/mrkayhyun/goscrape/pkg/fetcher"
	"github.com/mrkayhyun/goscrape/pkg/proxy"
	"github.com/mrkayhyun/goscrape/pkg/spider"
)

func main() {
	// ── Configure Spider ──────────────────────────────────────────────────
	cfg := spider.DefaultSpiderConfig()
	cfg.ConcurrentRequests = 4
	cfg.MaxRetries = 2
	cfg.OutputFile = "output.jsonl"

	// Optional: proxy rotation
	cfg.Proxy = proxy.New([]string{
		// "http://proxy1:8080",
		// "http://proxy2:8080",
	}, proxy.RoundRobin)

	// Optional: block certain domains
	cfg.BlockedDomains = []string{"ads.example.com"}

	s := spider.New(cfg)

	// ── Define Callback ───────────────────────────────────────────────────
	var parseQuotes func(*fetcher.Response, *spider.Request) ([]*spider.Request, []spider.Item, error)
	parseQuotes = func(resp *fetcher.Response, req *spider.Request) ([]*spider.Request, []spider.Item, error) {
		var items []spider.Item
		var nextReqs []*spider.Request

		quotes, err := resp.CSS(".quote")
		if err != nil {
			return nil, nil, err
		}

		// Direct iteration over All()
		for _, q := range quotes.All() {
			text := q.MustCSS(".text").First()
			author := q.MustCSS(".author").First()
			tags := q.MustCSS(".tag").GetAllText()

			if text == nil || author == nil {
				continue
			}

			items = append(items, spider.Item{
				"text":   text.AllText(),
				"author": author.AllText(),
				"tags":   tags,
				"url":    req.URL,
			})
		}

		// Follow pagination
		if nextBtn := resp.MustCSS("li.next a").First(); nextBtn != nil {
			nextURL, err := resp.URLJoin(nextBtn.Attr("href"))
			if err == nil {
				nextReqs = append(nextReqs, &spider.Request{
					URL:      nextURL,
					Callback: parseQuotes,
				})
			}
		}

		return nextReqs, items, nil
	}

	// ── Stream items while crawling ────────────────────────────────────────
	go func() {
		for item := range s.Stream() {
			fmt.Printf("Item: %s — %s\n", item["text"], item["author"])
		}
	}()

	// ── Start Crawling ────────────────────────────────────────────────────
	if err := s.Start([]string{"https://quotes.toscrape.com/"}, parseQuotes); err != nil {
		log.Fatal(err)
	}

	fmt.Printf("\nTotal scraped: %d items\n", s.TotalScraped())
}
