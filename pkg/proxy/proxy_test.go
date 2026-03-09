package proxy_test

import (
	"testing"

	"github.com/mrkayhyun/goscrape/pkg/proxy"
)

func TestRotator_RoundRobin(t *testing.T) {
	proxies := []string{"http://p1:8080", "http://p2:8080", "http://p3:8080"}
	r := proxy.New(proxies, proxy.RoundRobin)

	got := []string{r.Next(), r.Next(), r.Next(), r.Next()}
	expected := []string{proxies[0], proxies[1], proxies[2], proxies[0]}
	for i, v := range expected {
		if got[i] != v {
			t.Errorf("RoundRobin[%d]: want %q got %q", i, v, got[i])
		}
	}
}

func TestRotator_Sticky(t *testing.T) {
	proxies := []string{"http://first:8080", "http://second:8080"}
	r := proxy.New(proxies, proxy.Sticky)

	for i := 0; i < 5; i++ {
		if got := r.Next(); got != proxies[0] {
			t.Errorf("Sticky[%d]: want %q got %q", i, proxies[0], got)
		}
	}
}

func TestRotator_Random(t *testing.T) {
	proxies := []string{"http://p1:8080", "http://p2:8080", "http://p3:8080"}
	r := proxy.New(proxies, proxy.Random)

	set := make(map[string]bool)
	for i := 0; i < 100; i++ {
		p := r.Next()
		set[p] = true
	}
	// With 100 draws from 3 proxies, very likely all appear
	if len(set) < 2 {
		t.Errorf("Random: expected variety, got only %v", set)
	}
}

func TestRotator_Empty(t *testing.T) {
	r := proxy.New(nil, proxy.RoundRobin)
	if got := r.Next(); got != "" {
		t.Errorf("empty rotator: want empty string got %q", got)
	}
}

func TestRotator_AddRemove(t *testing.T) {
	r := proxy.New([]string{"http://p1:8080"}, proxy.RoundRobin)

	r.Add("http://p2:8080")
	if r.Len() != 2 {
		t.Errorf("after Add: want 2 got %d", r.Len())
	}

	r.Remove("http://p1:8080")
	if r.Len() != 1 {
		t.Errorf("after Remove: want 1 got %d", r.Len())
	}

	if got := r.Next(); got != "http://p2:8080" {
		t.Errorf("after Remove, Next: want http://p2:8080 got %q", got)
	}
}

func TestRotator_Len(t *testing.T) {
	r := proxy.New([]string{"a", "b", "c"}, proxy.RoundRobin)
	if r.Len() != 3 {
		t.Errorf("Len: want 3 got %d", r.Len())
	}
}
