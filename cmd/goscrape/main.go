// goscrape - A Go web scraping toolkit inspired by Python's Scrapling.
// Usage: goscrape <url> [css-selector]
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"

	"github.com/mrkayhyun/goscrape/pkg/fetcher"
	"github.com/mrkayhyun/goscrape/pkg/parser"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "Usage: goscrape <url> [css-selector]")
		fmt.Fprintln(os.Stderr, "Examples:")
		fmt.Fprintln(os.Stderr, "  goscrape https://example.com")
		fmt.Fprintln(os.Stderr, "  goscrape https://example.com 'h1'")
		fmt.Fprintln(os.Stderr, "  goscrape https://example.com 'a' --attr href")
		os.Exit(1)
	}

	rawURL := os.Args[1]
	cssSelector := ""
	if len(os.Args) >= 3 {
		cssSelector = os.Args[2]
	}

	f := fetcher.New()
	resp, err := f.Get(rawURL)
	if err != nil {
		log.Fatalf("fetch error: %v", err)
	}

	fmt.Printf("Status: %d | URL: %s\n\n", resp.StatusCode, resp.URL)

	if cssSelector == "" {
		// Print page title and body summary
		if title := resp.MustCSS("title").First(); title != nil {
			fmt.Printf("Title: %s\n", title.AllText())
		}
		if h1 := resp.MustCSS("h1").First(); h1 != nil {
			fmt.Printf("H1:    %s\n", h1.AllText())
		}
		links := resp.MustCSS("a[href]")
		fmt.Printf("\nFound %d links:\n", links.Len())
		links.Each(func(i int, sel *parser.Selector) {
			if i >= 10 {
				return
			}
			fmt.Printf("  [%d] %s -> %s\n", i+1, sel.AllText(), sel.Attr("href"))
		})
		return
	}

	// Apply CSS selector and output results as JSON
	results, err := resp.CSS(cssSelector)
	if err != nil {
		log.Fatalf("CSS selector error: %v", err)
	}

	output := make([]map[string]interface{}, 0, results.Len())
	results.Each(func(_ int, sel *parser.Selector) {
		output = append(output, map[string]interface{}{
			"tag":   sel.Tag(),
			"text":  sel.AllText(),
			"attrs": sel.Attrs(),
		})
	})

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(output); err != nil {
		log.Fatalf("JSON encode error: %v", err)
	}
}
