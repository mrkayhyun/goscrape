package parser

import (
	"fmt"
	"regexp"
	"strings"
)

// Selectors is a list of Selector elements with batch operations.
type Selectors struct {
	items   []*Selector
	baseURL string
	storage AdaptiveStorage
}

// Len returns the number of elements.
func (s *Selectors) Len() int {
	return len(s.items)
}

// IsEmpty returns true if there are no elements.
func (s *Selectors) IsEmpty() bool {
	return len(s.items) == 0
}

// First returns the first element, or nil if empty.
func (s *Selectors) First() *Selector {
	if len(s.items) == 0 {
		return nil
	}
	return s.items[0]
}

// Last returns the last element, or nil if empty.
func (s *Selectors) Last() *Selector {
	if len(s.items) == 0 {
		return nil
	}
	return s.items[len(s.items)-1]
}

// Get returns the element at index i, or nil if out of range.
func (s *Selectors) Get(i int) *Selector {
	if i < 0 || i >= len(s.items) {
		return nil
	}
	return s.items[i]
}

// All returns all elements as a slice.
func (s *Selectors) All() []*Selector {
	result := make([]*Selector, len(s.items))
	copy(result, s.items)
	return result
}

// Each iterates over all elements, calling fn for each.
func (s *Selectors) Each(fn func(i int, sel *Selector)) {
	for i, item := range s.items {
		fn(i, item)
	}
}

// Filter returns a new Selectors containing only elements for which fn returns true.
func (s *Selectors) Filter(fn func(*Selector) bool) *Selectors {
	var result []*Selector
	for _, item := range s.items {
		if fn(item) {
			result = append(result, item)
		}
	}
	return &Selectors{items: result, baseURL: s.baseURL, storage: s.storage}
}

// Find returns the first element for which fn returns true, or nil.
func (s *Selectors) Find(fn func(*Selector) bool) *Selector {
	for _, item := range s.items {
		if fn(item) {
			return item
		}
	}
	return nil
}

// CSS applies a CSS selector to every element and returns the combined results.
func (s *Selectors) CSS(query string) (*Selectors, error) {
	var result []*Selector
	for _, item := range s.items {
		sub, err := item.CSS(query)
		if err != nil {
			return nil, err
		}
		result = append(result, sub.items...)
	}
	return &Selectors{items: result, baseURL: s.baseURL, storage: s.storage}, nil
}

// XPath applies an XPath expression to every element and returns the combined results.
func (s *Selectors) XPath(expr string) (*Selectors, error) {
	var result []*Selector
	for _, item := range s.items {
		sub, err := item.XPath(expr)
		if err != nil {
			return nil, err
		}
		result = append(result, sub.items...)
	}
	return &Selectors{items: result, baseURL: s.baseURL, storage: s.storage}, nil
}

// GetAllText returns all text contents as a slice.
func (s *Selectors) GetAllText() []string {
	result := make([]string, len(s.items))
	for i, item := range s.items {
		result[i] = item.AllText()
	}
	return result
}

// GetText returns all direct text contents as a slice.
func (s *Selectors) GetText() []string {
	result := make([]string, len(s.items))
	for i, item := range s.items {
		result[i] = item.Text()
	}
	return result
}

// GetAttrs returns the specified attribute from all elements.
func (s *Selectors) GetAttrs(name string) []string {
	result := make([]string, 0, len(s.items))
	for _, item := range s.items {
		if v := item.Attr(name); v != "" {
			result = append(result, v)
		}
	}
	return result
}

// Re applies a regex pattern to all elements' text and returns all matches.
func (s *Selectors) Re(pattern string) ([]string, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("invalid regex %q: %w", pattern, err)
	}
	var results []string
	for _, item := range s.items {
		matches := re.FindAllString(item.AllText(), -1)
		results = append(results, matches...)
	}
	return results, nil
}

// ReFirst applies a regex pattern and returns the first match across all elements.
func (s *Selectors) ReFirst(pattern string) (string, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return "", fmt.Errorf("invalid regex %q: %w", pattern, err)
	}
	for _, item := range s.items {
		if m := re.FindString(item.AllText()); m != "" {
			return m, nil
		}
	}
	return "", nil
}

// Strings returns a human-readable representation of all elements.
func (s *Selectors) Strings() []string {
	result := make([]string, len(s.items))
	for i, item := range s.items {
		result[i] = item.String()
	}
	return result
}

// String implements fmt.Stringer.
func (s *Selectors) String() string {
	return fmt.Sprintf("Selectors(%d)[%s]", len(s.items), strings.Join(s.Strings(), ", "))
}
