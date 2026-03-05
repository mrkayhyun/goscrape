package parser

import (
	"strings"

	"golang.org/x/net/html"
)

// ElementProperties holds the stored properties of an element for adaptive tracking.
type ElementProperties struct {
	Tag        string
	Text       string
	Attrs      map[string]string
	Path       string
	SiblingIdx int
	ParentTag  string
}

// similarityScore computes how similar a node is to stored element properties.
// Returns a score between 0.0 and 1.0.
func similarityScore(node *html.Node, props *ElementProperties) float64 {
	if node.Type != html.ElementNode {
		return 0
	}

	var score float64
	weights := struct {
		tag     float64
		text    float64
		attrs   float64
		path    float64
		sibling float64
		parent  float64
	}{0.25, 0.25, 0.20, 0.15, 0.10, 0.05}

	// Tag name
	if node.Data == props.Tag {
		score += weights.tag
	}

	// Text content similarity
	nodeText := strings.TrimSpace(extractText(node))
	if props.Text != "" && nodeText != "" {
		score += weights.text * sequenceSimilarity(nodeText, props.Text)
	} else if props.Text == "" && nodeText == "" {
		score += weights.text
	}

	// Attribute similarity
	nodeAttrs := attrsToMap(node.Attr)
	attrSim := mapSimilarity(nodeAttrs, props.Attrs)
	score += weights.attrs * attrSim

	// Path similarity
	nodePath := nodeCSSPath(node)
	if nodePath != "" && props.Path != "" {
		score += weights.path * sequenceSimilarity(nodePath, props.Path)
	}

	// Sibling index
	sibIdx := siblingIndex(node)
	if sibIdx == props.SiblingIdx {
		score += weights.sibling
	} else {
		diff := sibIdx - props.SiblingIdx
		if diff < 0 {
			diff = -diff
		}
		if diff <= 2 {
			score += weights.sibling * (1.0 - float64(diff)*0.3)
		}
	}

	// Parent tag
	if node.Parent != nil && node.Parent.Type == html.ElementNode {
		if node.Parent.Data == props.ParentTag {
			score += weights.parent
		}
	}

	return score
}

// sequenceSimilarity returns a ratio between 0 and 1 using a simple LCS approach.
func sequenceSimilarity(a, b string) float64 {
	if a == b {
		return 1.0
	}
	if len(a) == 0 || len(b) == 0 {
		return 0.0
	}
	lcs := lcsLength([]rune(a), []rune(b))
	return 2.0 * float64(lcs) / float64(len([]rune(a))+len([]rune(b)))
}

// lcsLength computes the length of the longest common subsequence.
func lcsLength(a, b []rune) int {
	m, n := len(a), len(b)
	if m > 500 {
		m = 500
		a = a[:m]
	}
	if n > 500 {
		n = 500
		b = b[:n]
	}
	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}
	for i := 1; i <= m; i++ {
		for j := 1; j <= n; j++ {
			if a[i-1] == b[j-1] {
				dp[i][j] = dp[i-1][j-1] + 1
			} else if dp[i-1][j] > dp[i][j-1] {
				dp[i][j] = dp[i-1][j]
			} else {
				dp[i][j] = dp[i][j-1]
			}
		}
	}
	return dp[m][n]
}

// mapSimilarity returns similarity between two attribute maps.
func mapSimilarity(a, b map[string]string) float64 {
	if len(a) == 0 && len(b) == 0 {
		return 1.0
	}
	if len(a) == 0 || len(b) == 0 {
		return 0.0
	}
	matches := 0
	for k, va := range a {
		if vb, ok := b[k]; ok && va == vb {
			matches++
		}
	}
	total := len(a)
	if len(b) > total {
		total = len(b)
	}
	return float64(matches) / float64(total)
}

// attrsToMap converts html.Attribute slice to map.
func attrsToMap(attrs []html.Attribute) map[string]string {
	m := make(map[string]string, len(attrs))
	for _, a := range attrs {
		m[a.Key] = a.Val
	}
	return m
}

// siblingIndex returns the 0-based index among element siblings.
func siblingIndex(node *html.Node) int {
	if node.Parent == nil {
		return 0
	}
	idx := 0
	for c := node.Parent.FirstChild; c != nil; c = c.NextSibling {
		if c == node {
			return idx
		}
		if c.Type == html.ElementNode {
			idx++
		}
	}
	return 0
}

// nodeCSSPath builds a simple CSS path string for a node.
func nodeCSSPath(node *html.Node) string {
	var parts []string
	for n := node; n != nil && n.Type == html.ElementNode; n = n.Parent {
		parts = append([]string{n.Data}, parts...)
	}
	return strings.Join(parts, " > ")
}

// extractElementProps extracts properties from a node for storage.
func extractElementProps(node *html.Node) *ElementProperties {
	props := &ElementProperties{
		Tag:        node.Data,
		Text:       strings.TrimSpace(extractText(node)),
		Attrs:      attrsToMap(node.Attr),
		Path:       nodeCSSPath(node),
		SiblingIdx: siblingIndex(node),
	}
	if node.Parent != nil && node.Parent.Type == html.ElementNode {
		props.ParentTag = node.Parent.Data
	}
	return props
}
