// Package parser provides HTML parsing with CSS/XPath selectors and adaptive element tracking.
// Inspired by Python's Scrapling library.
package parser

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/andybalholm/cascadia"
	"github.com/antchfx/htmlquery"
	"golang.org/x/net/html"
)

// Selector wraps an HTML node and provides rich selection and traversal methods.
type Selector struct {
	node    *html.Node
	baseURL string
	storage AdaptiveStorage
}

// AdaptiveStorage is the interface for saving/retrieving element properties for adaptive tracking.
type AdaptiveStorage interface {
	Save(id string, props *ElementProperties) error
	Load(id string) (*ElementProperties, error)
}

// NewSelector creates a Selector from raw HTML bytes.
func NewSelector(htmlBytes []byte, baseURL string, store AdaptiveStorage) (*Selector, error) {
	doc, err := html.Parse(bytes.NewReader(htmlBytes))
	if err != nil {
		return nil, fmt.Errorf("parse error: %w", err)
	}
	return &Selector{node: doc, baseURL: baseURL, storage: store}, nil
}

// NewSelectorFromString creates a Selector from an HTML string.
func NewSelectorFromString(htmlStr, baseURL string, store AdaptiveStorage) (*Selector, error) {
	return NewSelector([]byte(htmlStr), baseURL, store)
}

// newSelectorFromNode wraps an existing node into a Selector.
func (s *Selector) newSelectorFromNode(n *html.Node) *Selector {
	return &Selector{node: n, baseURL: s.baseURL, storage: s.storage}
}

// CSS selects elements matching a CSS3 selector.
// Returns a Selectors list (may be empty).
func (s *Selector) CSS(query string) (*Selectors, error) {
	sel, err := cascadia.ParseGroup(query)
	if err != nil {
		return nil, fmt.Errorf("invalid CSS selector %q: %w", query, err)
	}
	matched := cascadia.QueryAll(s.node, sel)
	result := make([]*Selector, len(matched))
	for i, n := range matched {
		result[i] = s.newSelectorFromNode(n)
	}
	return &Selectors{items: result, baseURL: s.baseURL, storage: s.storage}, nil
}

// MustCSS is like CSS but panics on error.
func (s *Selector) MustCSS(query string) *Selectors {
	sel, err := s.CSS(query)
	if err != nil {
		panic(err)
	}
	return sel
}

// XPath selects elements matching an XPath expression.
func (s *Selector) XPath(expr string) (*Selectors, error) {
	nodes, err := htmlquery.QueryAll(s.node, expr)
	if err != nil {
		return nil, fmt.Errorf("invalid XPath expression %q: %w", expr, err)
	}
	result := make([]*Selector, len(nodes))
	for i, n := range nodes {
		result[i] = s.newSelectorFromNode(n)
	}
	return &Selectors{items: result, baseURL: s.baseURL, storage: s.storage}, nil
}

// MustXPath is like XPath but panics on error.
func (s *Selector) MustXPath(expr string) *Selectors {
	sel, err := s.XPath(expr)
	if err != nil {
		panic(err)
	}
	return sel
}

// FindByText finds the first element whose text contains the given string.
// Pass exact=true to require an exact match.
func (s *Selector) FindByText(text string, exact bool) *Selector {
	var found *html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if found != nil {
			return
		}
		if n.Type == html.ElementNode {
			t := strings.TrimSpace(extractText(n))
			if exact {
				if t == text {
					found = n
					return
				}
			} else {
				if strings.Contains(t, text) {
					found = n
					return
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(s.node)
	if found == nil {
		return nil
	}
	return s.newSelectorFromNode(found)
}

// FindAllByText returns all elements whose text contains the given string.
func (s *Selector) FindAllByText(text string, exact bool) *Selectors {
	var results []*Selector
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			t := strings.TrimSpace(extractText(n))
			if exact {
				if t == text {
					results = append(results, s.newSelectorFromNode(n))
				}
			} else {
				if strings.Contains(t, text) {
					results = append(results, s.newSelectorFromNode(n))
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(s.node)
	return &Selectors{items: results, baseURL: s.baseURL, storage: s.storage}
}

// FindByRegex finds the first element whose text matches the regex pattern.
func (s *Selector) FindByRegex(pattern string) (*Selector, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("invalid regex %q: %w", pattern, err)
	}
	var found *html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if found != nil {
			return
		}
		if n.Type == html.ElementNode {
			t := strings.TrimSpace(extractText(n))
			if re.MatchString(t) {
				found = n
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(s.node)
	if found == nil {
		return nil, nil
	}
	return s.newSelectorFromNode(found), nil
}

// FindSimilar returns all elements structurally similar to this element.
// Similarity is computed using tag, text, attributes, path, and sibling index.
func (s *Selector) FindSimilar(threshold float64) *Selectors {
	if s.node.Parent == nil {
		return &Selectors{baseURL: s.baseURL, storage: s.storage}
	}
	props := extractElementProps(s.node)
	root := s.node
	for root.Parent != nil {
		root = root.Parent
	}

	var results []*Selector
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n != s.node && n.Type == html.ElementNode {
			score := similarityScore(n, props)
			if score >= threshold {
				results = append(results, s.newSelectorFromNode(n))
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return &Selectors{items: results, baseURL: s.baseURL, storage: s.storage}
}

// Save stores this element's properties in adaptive storage under the given identifier.
func (s *Selector) Save(id string) error {
	if s.storage == nil {
		return fmt.Errorf("no storage configured")
	}
	if s.node == nil || s.node.Type != html.ElementNode {
		return fmt.Errorf("cannot save non-element node")
	}
	props := extractElementProps(s.node)
	return s.storage.Save(id, props)
}

// Retrieve finds the best matching element using the properties stored under id.
// Returns nil if no element meets the threshold.
func (s *Selector) Retrieve(id string, threshold float64) (*Selector, error) {
	if s.storage == nil {
		return nil, fmt.Errorf("no storage configured")
	}
	props, err := s.storage.Load(id)
	if err != nil {
		return nil, err
	}

	root := s.node
	for root.Parent != nil {
		root = root.Parent
	}

	var best *html.Node
	bestScore := 0.0
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			score := similarityScore(n, props)
			if score > bestScore {
				bestScore = score
				best = n
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)

	if best == nil || bestScore < threshold {
		return nil, nil
	}
	return s.newSelectorFromNode(best), nil
}

// --- Content Extraction ---

// Text returns the direct text content of this element (not recursive).
func (s *Selector) Text() string {
	var b strings.Builder
	for c := s.node.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		}
	}
	return strings.TrimSpace(b.String())
}

// AllText returns all text content recursively.
func (s *Selector) AllText() string {
	return strings.TrimSpace(extractText(s.node))
}

// HTML returns the inner HTML of this element.
func (s *Selector) HTML() string {
	var b bytes.Buffer
	for c := s.node.FirstChild; c != nil; c = c.NextSibling {
		html.Render(&b, c) //nolint:errcheck
	}
	return b.String()
}

// OuterHTML returns the outer HTML including the element itself.
func (s *Selector) OuterHTML() string {
	var b bytes.Buffer
	html.Render(&b, s.node) //nolint:errcheck
	return b.String()
}

// Tag returns the tag name of this element.
func (s *Selector) Tag() string {
	if s.node.Type == html.ElementNode {
		return s.node.Data
	}
	return ""
}

// Attr returns the value of an attribute, or empty string if not found.
func (s *Selector) Attr(name string) string {
	for _, a := range s.node.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

// Attrs returns all attributes as a map.
func (s *Selector) Attrs() map[string]string {
	return attrsToMap(s.node.Attr)
}

// JSON parses the text content of this element as JSON.
func (s *Selector) JSON() (interface{}, error) {
	var v interface{}
	if err := json.Unmarshal([]byte(s.AllText()), &v); err != nil {
		return nil, fmt.Errorf("JSON parse error: %w", err)
	}
	return v, nil
}

// Re returns all regex matches from AllText().
func (s *Selector) Re(pattern string) ([]string, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	return re.FindAllString(s.AllText(), -1), nil
}

// ReFirst returns the first regex match from AllText().
func (s *Selector) ReFirst(pattern string) (string, error) {
	matches, err := s.Re(pattern)
	if err != nil || len(matches) == 0 {
		return "", err
	}
	return matches[0], nil
}

// URLJoin resolves a relative URL against this selector's base URL.
func (s *Selector) URLJoin(ref string) (string, error) {
	base, err := url.Parse(s.baseURL)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(ref)
	if err != nil {
		return "", err
	}
	return base.ResolveReference(u).String(), nil
}

// --- Navigation ---

// Parent returns the parent element.
func (s *Selector) Parent() *Selector {
	p := s.node.Parent
	for p != nil && p.Type != html.ElementNode {
		p = p.Parent
	}
	if p == nil {
		return nil
	}
	return s.newSelectorFromNode(p)
}

// Children returns all direct child elements.
func (s *Selector) Children() *Selectors {
	var result []*Selector
	for c := s.node.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode {
			result = append(result, s.newSelectorFromNode(c))
		}
	}
	return &Selectors{items: result, baseURL: s.baseURL, storage: s.storage}
}

// Siblings returns all sibling elements (excluding self).
func (s *Selector) Siblings() *Selectors {
	if s.node.Parent == nil {
		return &Selectors{baseURL: s.baseURL, storage: s.storage}
	}
	var result []*Selector
	for c := s.node.Parent.FirstChild; c != nil; c = c.NextSibling {
		if c != s.node && c.Type == html.ElementNode {
			result = append(result, s.newSelectorFromNode(c))
		}
	}
	return &Selectors{items: result, baseURL: s.baseURL, storage: s.storage}
}

// Next returns the next sibling element.
func (s *Selector) Next() *Selector {
	for n := s.node.NextSibling; n != nil; n = n.NextSibling {
		if n.Type == html.ElementNode {
			return s.newSelectorFromNode(n)
		}
	}
	return nil
}

// Previous returns the previous sibling element.
func (s *Selector) Previous() *Selector {
	for n := s.node.PrevSibling; n != nil; n = n.PrevSibling {
		if n.Type == html.ElementNode {
			return s.newSelectorFromNode(n)
		}
	}
	return nil
}

// Path returns the ancestor chain from root to this element.
func (s *Selector) Path() []*Selector {
	var path []*Selector
	for n := s.node; n != nil && n.Type == html.ElementNode; n = n.Parent {
		path = append([]*Selector{s.newSelectorFromNode(n)}, path...)
	}
	return path
}

// String implements fmt.Stringer.
func (s *Selector) String() string {
	return fmt.Sprintf("<%s>%s</%s>", s.Tag(), s.Text(), s.Tag())
}

// extractText recursively extracts all text from a node.
func extractText(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		b.WriteString(extractText(c))
	}
	return b.String()
}

// Adaptor is an alias for Selector for compatibility.
type Adaptor = Selector
