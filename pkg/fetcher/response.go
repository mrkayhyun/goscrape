package fetcher

import (
	"net/http"

	"github.com/mrkayhyun/goscrape/pkg/parser"
)

// Response represents an HTTP response with embedded Selector for parsing.
type Response struct {
	*parser.Selector
	StatusCode int
	Headers    http.Header
	Body       []byte
	URL        string
}
