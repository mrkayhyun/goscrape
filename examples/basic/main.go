// Example: basic HTTP fetching and CSS selection.
package main

import (
	"fmt"
	"log"

	"github.com/mrkayhyun/goscrape/pkg/fetcher"
	"github.com/mrkayhyun/goscrape/pkg/parser"
)

func main() {
	// ── 1. Basic Fetch ──────────────────────────────────────────────────────
	f := fetcher.New()
	resp, err := f.Get("https://quotes.toscrape.com/")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Status: %d\n", resp.StatusCode)

	// ── 2. CSS Selection ───────────────────────────────────────────────────
	quotes := resp.MustCSS(".quote")
	fmt.Printf("Found %d quotes\n", quotes.Len())

	quotes.Each(func(i int, q *parser.Selector) {
		text := q.MustCSS(".text").First()
		author := q.MustCSS(".author").First()
		if text != nil && author != nil {
			fmt.Printf("[%d] %s — %s\n", i+1, text.AllText(), author.AllText())
		}
	})

	// ── 3. XPath ──────────────────────────────────────────────────────────
	titles, err := resp.XPath("//h1")
	if err != nil {
		log.Fatal(err)
	}
	if h1 := titles.First(); h1 != nil {
		fmt.Println("H1:", h1.AllText())
	}

	// ── 4. Text Search ────────────────────────────────────────────────────
	el := resp.FindByText("Next", false)
	if el != nil {
		fmt.Println("Found 'Next' element:", el.Tag())
	}

	// ── 5. Adaptive Tracking ──────────────────────────────────────────────
	// Save an element with an identifier
	if first := quotes.First(); first != nil {
		if err := first.Save("first-quote"); err != nil {
			log.Println("save error:", err)
		}
		fmt.Println("Saved first quote for adaptive retrieval")

		// On the next scrape of the same site, retrieve even if DOM changed:
		retrieved, err := first.Retrieve("first-quote", 0.6)
		if err != nil {
			log.Println("retrieve error:", err)
		} else if retrieved != nil {
			fmt.Println("Retrieved element:", retrieved.AllText())
		}
	}
}
