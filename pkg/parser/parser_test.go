package parser_test

import (
	"strings"
	"testing"

	"github.com/mrkayhyun/goscrape/pkg/parser"
)

const sampleHTML = `<!DOCTYPE html>
<html>
<head><title>Test Page</title></head>
<body>
  <h1 id="title">Hello World</h1>
  <p class="intro">This is a <strong>test</strong> page.</p>
  <ul>
    <li class="item">Item 1</li>
    <li class="item">Item 2</li>
    <li class="item">Item 3</li>
  </ul>
  <a href="/relative" class="link">Relative Link</a>
  <a href="https://example.com" class="link external">External Link</a>
  <div class="data">{"key": "value", "num": 42}</div>
  <div id="prices">
    <span class="price">$10.99</span>
    <span class="price">$24.50</span>
    <span class="price">$5.00</span>
  </div>
</body>
</html>`

func newSelector(t *testing.T, html string) *parser.Selector {
	t.Helper()
	s, err := parser.NewSelectorFromString(html, "https://example.com", nil)
	if err != nil {
		t.Fatalf("NewSelectorFromString: %v", err)
	}
	return s
}

// --- CSS Selector Tests ---

func TestCSS_Basic(t *testing.T) {
	s := newSelector(t, sampleHTML)
	items, err := s.CSS("li.item")
	if err != nil {
		t.Fatalf("CSS: %v", err)
	}
	if items.Len() != 3 {
		t.Errorf("want 3 items got %d", items.Len())
	}
}

func TestCSS_Empty(t *testing.T) {
	s := newSelector(t, sampleHTML)
	items, err := s.CSS(".nonexistent")
	if err != nil {
		t.Fatalf("CSS: %v", err)
	}
	if !items.IsEmpty() {
		t.Errorf("expected empty result")
	}
}

func TestCSS_Invalid(t *testing.T) {
	s := newSelector(t, sampleHTML)
	_, err := s.CSS("##invalid")
	if err == nil {
		t.Fatal("expected error for invalid CSS selector")
	}
}

func TestMustCSS_Panics(t *testing.T) {
	s := newSelector(t, sampleHTML)
	defer func() {
		if r := recover(); r == nil {
			t.Error("expected panic for invalid CSS selector")
		}
	}()
	s.MustCSS("##invalid")
}

func TestCSS_ID(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, err := s.CSS("#title")
	if err != nil {
		t.Fatalf("CSS: %v", err)
	}
	if elems.Len() != 1 {
		t.Errorf("want 1 got %d", elems.Len())
	}
	if elems.First().Text() != "Hello World" {
		t.Errorf("want 'Hello World' got %q", elems.First().Text())
	}
}

// --- XPath Tests ---

func TestXPath_Basic(t *testing.T) {
	s := newSelector(t, sampleHTML)
	items, err := s.XPath("//li[@class='item']")
	if err != nil {
		t.Fatalf("XPath: %v", err)
	}
	if items.Len() != 3 {
		t.Errorf("want 3 got %d", items.Len())
	}
}

func TestXPath_Invalid(t *testing.T) {
	s := newSelector(t, sampleHTML)
	_, err := s.XPath("///invalid[[[")
	if err == nil {
		t.Fatal("expected error for invalid XPath")
	}
}

func TestXPath_Text(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, err := s.XPath("//h1")
	if err != nil {
		t.Fatalf("XPath: %v", err)
	}
	if elems.Len() != 1 {
		t.Errorf("want 1 h1 got %d", elems.Len())
	}
	if elems.First().Text() != "Hello World" {
		t.Errorf("want 'Hello World' got %q", elems.First().Text())
	}
}

// --- Text / AllText Tests ---

func TestText_Direct(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, _ := s.CSS("p.intro")
	if elems.Len() == 0 {
		t.Fatal("no p.intro found")
	}
	// Text() returns direct text only (not nested)
	text := elems.First().Text()
	if text == "" {
		t.Error("expected non-empty direct text")
	}
}

func TestAllText_Recursive(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, _ := s.CSS("p.intro")
	if elems.Len() == 0 {
		t.Fatal("no p.intro found")
	}
	text := elems.First().AllText()
	if !strings.Contains(text, "test") {
		t.Errorf("AllText should contain nested 'test', got %q", text)
	}
}

// --- Attr Tests ---

func TestAttr(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, _ := s.CSS("a.link")
	if elems.Len() == 0 {
		t.Fatal("no links found")
	}
	href := elems.First().Attr("href")
	if href == "" {
		t.Error("expected non-empty href")
	}
}

func TestAttrs(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, _ := s.CSS("#title")
	attrs := elems.First().Attrs()
	if attrs["id"] != "title" {
		t.Errorf("want id='title' got %q", attrs["id"])
	}
}

func TestAttr_Missing(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, _ := s.CSS("h1")
	val := elems.First().Attr("nonexistent")
	if val != "" {
		t.Errorf("missing attr should return empty string, got %q", val)
	}
}

// --- Tag Tests ---

func TestTag(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, _ := s.CSS("h1")
	if elems.First().Tag() != "h1" {
		t.Errorf("want h1 got %q", elems.First().Tag())
	}
}

// --- HTML/OuterHTML Tests ---

func TestHTML(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, _ := s.CSS("p.intro")
	html := elems.First().HTML()
	if !strings.Contains(html, "<strong>") {
		t.Errorf("HTML should contain <strong>, got %q", html)
	}
}

func TestOuterHTML(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, _ := s.CSS("h1")
	outer := elems.First().OuterHTML()
	if !strings.Contains(outer, "<h1") {
		t.Errorf("OuterHTML should contain <h1, got %q", outer)
	}
}

// --- FindByText Tests ---

func TestFindByText_Contains(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elem := s.FindByText("Hello", false)
	if elem == nil {
		t.Fatal("expected to find element containing 'Hello'")
	}
	// FindByText does a pre-order walk: first element containing "Hello" is the root html node
	tag := elem.Tag()
	if tag == "" {
		t.Errorf("expected a valid tag name, got empty string")
	}
}

func TestFindByText_Exact(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elem := s.FindByText("Hello World", true)
	if elem == nil {
		t.Fatal("expected to find element with exact text 'Hello World'")
	}
}

func TestFindByText_NotFound(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elem := s.FindByText("nonexistent text xyz", false)
	if elem != nil {
		t.Error("expected nil for not-found text")
	}
}

func TestFindAllByText(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems := s.FindAllByText("Item", false)
	if elems.Len() == 0 {
		t.Error("expected to find elements containing 'Item'")
	}
}

// --- FindByRegex Tests ---

func TestFindByRegex(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elem, err := s.FindByRegex(`\$\d+\.\d+`)
	if err != nil {
		t.Fatalf("FindByRegex: %v", err)
	}
	if elem == nil {
		t.Fatal("expected to find element matching price regex")
	}
}

func TestFindByRegex_Invalid(t *testing.T) {
	s := newSelector(t, sampleHTML)
	_, err := s.FindByRegex(`[invalid`)
	if err == nil {
		t.Fatal("expected error for invalid regex")
	}
}

// --- JSON Tests ---

func TestJSON(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, _ := s.CSS("div.data")
	if elems.Len() == 0 {
		t.Fatal("no div.data found")
	}
	v, err := elems.First().JSON()
	if err != nil {
		t.Fatalf("JSON: %v", err)
	}
	m, ok := v.(map[string]interface{})
	if !ok {
		t.Fatalf("expected map got %T", v)
	}
	if m["key"] != "value" {
		t.Errorf("want key='value' got %v", m["key"])
	}
}

// --- Re / ReFirst Tests ---

func TestRe(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, _ := s.CSS("#prices")
	matches, err := elems.First().Re(`\$[\d.]+`)
	if err != nil {
		t.Fatalf("Re: %v", err)
	}
	if len(matches) != 3 {
		t.Errorf("want 3 price matches got %d", len(matches))
	}
}

func TestReFirst(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, _ := s.CSS("#prices")
	first, err := elems.First().ReFirst(`\$[\d.]+`)
	if err != nil {
		t.Fatalf("ReFirst: %v", err)
	}
	if first == "" {
		t.Error("expected non-empty first match")
	}
}

// --- URLJoin Tests ---

func TestURLJoin_Relative(t *testing.T) {
	s := newSelector(t, sampleHTML)
	result, err := s.URLJoin("/path/to/page")
	if err != nil {
		t.Fatalf("URLJoin: %v", err)
	}
	if result != "https://example.com/path/to/page" {
		t.Errorf("want https://example.com/path/to/page got %q", result)
	}
}

func TestURLJoin_Absolute(t *testing.T) {
	s := newSelector(t, sampleHTML)
	result, err := s.URLJoin("https://other.com/page")
	if err != nil {
		t.Fatalf("URLJoin: %v", err)
	}
	if result != "https://other.com/page" {
		t.Errorf("want https://other.com/page got %q", result)
	}
}

// --- Navigation Tests ---

func TestParent(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, _ := s.CSS("h1")
	parent := elems.First().Parent()
	if parent == nil {
		t.Fatal("expected parent element")
	}
	if parent.Tag() != "body" {
		t.Errorf("expected parent to be body, got %q", parent.Tag())
	}
}

func TestChildren(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, _ := s.CSS("ul")
	children := elems.First().Children()
	if children.Len() != 3 {
		t.Errorf("want 3 li children got %d", children.Len())
	}
}

func TestSiblings(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, _ := s.CSS("h1")
	siblings := elems.First().Siblings()
	if siblings.Len() == 0 {
		t.Error("expected siblings for h1")
	}
}

func TestNext(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, _ := s.CSS("li.item")
	first := elems.First()
	next := first.Next()
	if next == nil {
		t.Fatal("expected next sibling")
	}
	if next.Tag() != "li" {
		t.Errorf("expected li got %q", next.Tag())
	}
}

func TestPrevious(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, _ := s.CSS("li.item")
	second := elems.Get(1)
	if second == nil {
		t.Fatal("expected second li")
	}
	prev := second.Previous()
	if prev == nil {
		t.Fatal("expected previous sibling")
	}
	if prev.Tag() != "li" {
		t.Errorf("expected li got %q", prev.Tag())
	}
}

func TestPath(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, _ := s.CSS("h1")
	path := elems.First().Path()
	if len(path) == 0 {
		t.Error("expected non-empty path")
	}
}

// --- Selectors Batch Tests ---

func TestSelectors_GetAllText(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, _ := s.CSS("li.item")
	texts := elems.GetAllText()
	if len(texts) != 3 {
		t.Errorf("want 3 texts got %d", len(texts))
	}
	for _, text := range texts {
		if !strings.HasPrefix(text, "Item") {
			t.Errorf("expected text starting with 'Item', got %q", text)
		}
	}
}

func TestSelectors_GetAttrs(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, _ := s.CSS("a.link")
	hrefs := elems.GetAttrs("href")
	if len(hrefs) != 2 {
		t.Errorf("want 2 hrefs got %d", len(hrefs))
	}
}

func TestSelectors_Filter(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, _ := s.CSS("a.link")
	external := elems.Filter(func(sel *parser.Selector) bool {
		return strings.HasPrefix(sel.Attr("href"), "https://")
	})
	if external.Len() != 1 {
		t.Errorf("want 1 external link got %d", external.Len())
	}
}

func TestSelectors_Re(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, _ := s.CSS(".price")
	matches, err := elems.Re(`\$[\d.]+`)
	if err != nil {
		t.Fatalf("Selectors.Re: %v", err)
	}
	if len(matches) != 3 {
		t.Errorf("want 3 price matches got %d: %v", len(matches), matches)
	}
}

func TestSelectors_FirstLast(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, _ := s.CSS("li.item")

	first := elems.First()
	if first == nil {
		t.Fatal("First returned nil")
	}
	if first.AllText() != "Item 1" {
		t.Errorf("First: want 'Item 1' got %q", first.AllText())
	}

	last := elems.Last()
	if last == nil {
		t.Fatal("Last returned nil")
	}
	if last.AllText() != "Item 3" {
		t.Errorf("Last: want 'Item 3' got %q", last.AllText())
	}
}

func TestSelectors_Get(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, _ := s.CSS("li.item")

	mid := elems.Get(1)
	if mid == nil {
		t.Fatal("Get(1) returned nil")
	}
	if mid.AllText() != "Item 2" {
		t.Errorf("Get(1): want 'Item 2' got %q", mid.AllText())
	}

	if elems.Get(-1) != nil {
		t.Error("Get(-1) should return nil")
	}
	if elems.Get(999) != nil {
		t.Error("Get(999) should return nil")
	}
}

func TestSelectors_Each(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, _ := s.CSS("li.item")
	count := 0
	elems.Each(func(i int, sel *parser.Selector) {
		count++
	})
	if count != 3 {
		t.Errorf("Each: want 3 got %d", count)
	}
}

func TestSelectors_Find(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, _ := s.CSS("li.item")
	found := elems.Find(func(sel *parser.Selector) bool {
		return sel.AllText() == "Item 2"
	})
	if found == nil {
		t.Fatal("Find should have found Item 2")
	}
}

func TestSelectors_CSS_Chained(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, _ := s.CSS("#prices")
	prices, err := elems.CSS(".price")
	if err != nil {
		t.Fatalf("Chained CSS: %v", err)
	}
	if prices.Len() != 3 {
		t.Errorf("want 3 prices got %d", prices.Len())
	}
}

// --- Adaptive Storage Tests ---

func TestSaveAndRetrieve(t *testing.T) {
	store := parser.NewMemoryStorage()
	s, err := parser.NewSelectorFromString(sampleHTML, "https://example.com", store)
	if err != nil {
		t.Fatalf("NewSelectorFromString: %v", err)
	}

	// Find and save h1
	elems, _ := s.CSS("h1")
	h1 := elems.First()
	if err := h1.Save("my-title"); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// Retrieve from same page
	retrieved, err := s.Retrieve("my-title", 0.5)
	if err != nil {
		t.Fatalf("Retrieve: %v", err)
	}
	if retrieved == nil {
		t.Fatal("Retrieve returned nil")
	}
	if retrieved.Tag() != "h1" {
		t.Errorf("want h1 got %q", retrieved.Tag())
	}
}

func TestSave_NoStorage(t *testing.T) {
	s, _ := parser.NewSelectorFromString(sampleHTML, "https://example.com", nil)
	elems, _ := s.CSS("h1")
	err := elems.First().Save("test")
	if err == nil {
		t.Fatal("expected error when no storage configured")
	}
}

// --- Similarity Tests ---

func TestFindSimilar(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, _ := s.CSS("li.item")
	if elems.Len() == 0 {
		t.Fatal("no li.item found")
	}
	// Find elements similar to first li
	first := elems.First()
	similar := first.FindSimilar(0.5)
	if similar.Len() == 0 {
		t.Error("expected to find similar elements (other li items)")
	}
}

// --- String Tests ---

func TestSelector_String(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, _ := s.CSS("h1")
	str := elems.First().String()
	if !strings.Contains(str, "h1") {
		t.Errorf("String should contain tag, got %q", str)
	}
}

func TestSelectors_String(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, _ := s.CSS("li.item")
	str := elems.String()
	if !strings.Contains(str, "Selectors(3)") {
		t.Errorf("Selectors.String should show count, got %q", str)
	}
}

// --- Edge Cases ---

func TestNewSelector_InvalidHTML(t *testing.T) {
	// Go's html.Parse is very lenient, but test with minimal content
	s, err := parser.NewSelectorFromString("", "https://example.com", nil)
	if err != nil {
		t.Fatalf("empty HTML should still parse: %v", err)
	}
	if s == nil {
		t.Error("expected non-nil selector for empty HTML")
	}
}

func TestCSS_NoResults_IsEmpty(t *testing.T) {
	s := newSelector(t, sampleHTML)
	elems, _ := s.CSS("table")
	if !elems.IsEmpty() {
		t.Error("expected empty for table selector")
	}
	if elems.First() != nil {
		t.Error("First() should return nil on empty Selectors")
	}
	if elems.Last() != nil {
		t.Error("Last() should return nil on empty Selectors")
	}
}
