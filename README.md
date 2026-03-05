# goscrape

> **Go로 구현된 적응형 웹 스크래핑 툴킷** | **Adaptive Web Scraping Toolkit in Go**
> Python의 [Scrapling](https://github.com/D4Vinci/Scrapling) 라이브러리를 Go로 마이그레이션한 프로젝트

---

## 한국어

### 소개

goscrape는 Python의 Scrapling 라이브러리를 Go 언어로 재구현한 웹 스크래핑 프레임워크입니다.
단일 HTTP 요청부터 대규모 동시 크롤링까지 처리할 수 있으며, Go의 성능과 간결함을 최대한 활용합니다.

### 주요 기능

| 기능 | 설명 |
|------|------|
| **CSS/XPath 선택자** | CSS3, XPath 표현식 완벽 지원 |
| **텍스트 & 정규식 탐색** | 텍스트 내용이나 정규식으로 요소 검색 |
| **적응형 요소 추적** | 웹사이트 구조가 바뀌어도 유사도 알고리즘으로 자동 재탐색 |
| **HTTP Fetcher** | 브라우저 헤더 위장, 쿠키 세션, 프록시 지원 |
| **Dynamic Fetcher** | Playwright 기반 JS 렌더링 (SPA 지원) |
| **Spider 프레임워크** | 동시 크롤링, 프록시 로테이션, 일시정지/재시작, 스트리밍 |
| **단일 바이너리** | Go 특성상 의존성 없이 단일 실행 파일로 배포 가능 |

### 아키텍처

```
goscrape/
├── pkg/
│   ├── parser/          # HTML 파싱, CSS/XPath 선택자, 적응형 추적
│   │   ├── selector.go      # Selector 핵심 클래스
│   │   ├── selectors.go     # Selectors (결과 목록) 클래스
│   │   ├── similarity.go    # 유사도 알고리즘 (LCS 기반)
│   │   └── storage_adapter.go # 스토리지 어댑터
│   ├── fetcher/         # HTTP 요청 & 브라우저 자동화
│   │   ├── fetcher.go       # Fetcher (HTTP + 세션)
│   │   ├── dynamic.go       # DynamicFetcher (Playwright)
│   │   └── response.go      # Response (Selector 내장)
│   ├── spider/          # 동시 크롤링 프레임워크
│   │   └── spider.go        # Spider (워커 풀, 큐, 스트리밍)
│   ├── storage/         # 적응형 추적 데이터 저장소
│   │   └── storage.go       # 메모리 & 파일 기반 스토리지
│   └── proxy/           # 프록시 로테이션
│       └── rotation.go      # RoundRobin / Random / Sticky
├── cmd/goscrape/        # CLI 도구
└── examples/            # 사용 예제
```

### 설치

```bash
git clone https://github.com/mrkayhyun/goscrape
cd goscrape
go build ./...

# Dynamic Fetcher (Playwright) 사용 시 브라우저 설치
go run github.com/playwright-community/playwright-go/cmd/playwright install chromium
```

### 빠른 시작

#### 기본 HTTP 스크래핑

```go
package main

import (
    "fmt"
    "github.com/mrkayhyun/goscrape/pkg/fetcher"
)

func main() {
    f := fetcher.New()
    resp, _ := f.Get("https://quotes.toscrape.com/")

    // CSS 선택자
    resp.MustCSS(".quote").Each(func(i int, q *parser.Selector) {
        text   := q.MustCSS(".text").First()
        author := q.MustCSS(".author").First()
        fmt.Printf("[%d] %s — %s\n", i+1, text.AllText(), author.AllText())
    })

    // XPath
    h1, _ := resp.XPath("//h1")
    fmt.Println(h1.First().AllText())

    // 텍스트로 검색
    el := resp.FindByText("Next", false)
    fmt.Println(el.Tag()) // "a" 또는 "span"
}
```

#### 적응형 요소 추적

```go
// 요소 저장 (사이트 구조가 나중에 바뀌어도 재탐색 가능)
title := resp.MustCSS("h1.product-title").First()
title.Save("product-title")

// 다음 스크랩 시 — DOM이 변경되어도 유사도로 자동 탐색
retrieved, _ := page.Retrieve("product-title", 0.6)
fmt.Println(retrieved.AllText())
```

#### Spider (동시 크롤링)

```go
cfg := spider.DefaultSpiderConfig()
cfg.ConcurrentRequests = 8
cfg.Proxy = proxy.New([]string{"http://p1:8080", "http://p2:8080"}, proxy.RoundRobin)

s := spider.New(cfg)

// 실시간 스트리밍
go func() {
    for item := range s.Stream() {
        fmt.Println(item["title"])
    }
}()

s.Start([]string{"https://example.com"}, func(resp *fetcher.Response, req *spider.Request) ([]*spider.Request, []spider.Item, error) {
    // 데이터 추출 & 다음 요청 반환
    return nextRequests, items, nil
})
```

#### JS 렌더링 (Dynamic Fetcher)

```go
d, _ := fetcher.NewDynamicFetcher(fetcher.DefaultDynamicConfig())
defer d.Close()

resp, _ := d.Get("https://spa-example.com")
data := resp.MustCSS(".dynamic-content").First().AllText()
```

### CLI 사용

```bash
# 기본 정보 출력
goscrape https://example.com

# CSS 선택자로 추출 (JSON 출력)
goscrape https://example.com "h1, h2, h3"
```

### Python Scrapling과의 대응 관계

| Python (Scrapling) | Go (goscrape) |
|---|---|
| `Selector.css(q)` | `selector.CSS(q)` |
| `Selector.xpath(q)` | `selector.XPath(q)` |
| `Selector.find_by_text(t)` | `selector.FindByText(t, exact)` |
| `Selector.find_similar()` | `selector.FindSimilar(threshold)` |
| `Selector.save(id)` | `selector.Save(id)` |
| `Selector.retrieve(id)` | `selector.Retrieve(id, threshold)` |
| `Fetcher()` | `fetcher.New()` |
| `DynamicFetcher()` | `fetcher.NewDynamicFetcher(cfg)` |
| `Spider()` | `spider.New(cfg)` |
| `spider.pause()` | `spider.Pause()` |

---

## English

### Overview

goscrape is a Go implementation of Python's [Scrapling](https://github.com/D4Vinci/Scrapling) web scraping library.
It handles everything from single HTTP requests to large-scale concurrent crawls, leveraging Go's performance and concurrency primitives.

### Features

| Feature | Description |
|---------|-------------|
| **CSS / XPath Selectors** | Full CSS3 and XPath 1.0 support |
| **Text & Regex Search** | Find elements by content or regex pattern |
| **Adaptive Element Tracking** | Relocate elements after DOM changes using LCS-based similarity scoring |
| **HTTP Fetcher** | Browser header spoofing, cookie sessions, proxy support |
| **Dynamic Fetcher** | Playwright-based JS rendering for SPAs |
| **Spider Framework** | Concurrent crawling, proxy rotation, pause/resume, streaming output |
| **Single Binary** | Deploy as a single self-contained executable |

### Architecture

```
goscrape/
├── pkg/
│   ├── parser/          # HTML parsing, CSS/XPath, adaptive tracking
│   │   ├── selector.go      # Core Selector type
│   │   ├── selectors.go     # Selectors list type with batch ops
│   │   ├── similarity.go    # LCS-based similarity scoring
│   │   └── storage_adapter.go
│   ├── fetcher/         # HTTP & browser automation
│   │   ├── fetcher.go       # Fetcher with sessions
│   │   ├── dynamic.go       # DynamicFetcher via Playwright
│   │   └── response.go      # Response (embeds Selector)
│   ├── spider/          # Concurrent crawl framework
│   │   └── spider.go        # Worker pool, queue, streaming
│   ├── storage/         # Adaptive tracking storage
│   │   └── storage.go       # In-memory & file-backed
│   └── proxy/           # Proxy rotation strategies
│       └── rotation.go
├── cmd/goscrape/        # CLI tool
└── examples/            # Usage examples
```

### Installation

```bash
git clone https://github.com/mrkayhyun/goscrape
cd goscrape
go build ./...

# For Dynamic Fetcher (Playwright)
go run github.com/playwright-community/playwright-go/cmd/playwright install chromium
```

### Quick Start

#### Basic Scraping

```go
f := fetcher.New()
resp, _ := f.Get("https://quotes.toscrape.com/")

resp.MustCSS(".quote").Each(func(i int, q *parser.Selector) {
    text   := q.MustCSS(".text").First()
    author := q.MustCSS(".author").First()
    fmt.Printf("[%d] %s — %s\n", i+1, text.AllText(), author.AllText())
})
```

#### Adaptive Element Tracking

```go
// Store element fingerprint
title := resp.MustCSS("h1.product-title").First()
title.Save("product-title")

// Later, even if DOM structure changes, retrieve by similarity
retrieved, _ := page.Retrieve("product-title", 0.6) // 0.6 = 60% similarity threshold
fmt.Println(retrieved.AllText())
```

#### Concurrent Spider

```go
cfg := spider.DefaultSpiderConfig()
cfg.ConcurrentRequests = 8
cfg.Proxy = proxy.New([]string{"http://p1:8080"}, proxy.RoundRobin)
cfg.OutputFile = "results.jsonl"

s := spider.New(cfg)
s.Start([]string{"https://example.com"}, callback)
```

#### JS Rendering

```go
d, _ := fetcher.NewDynamicFetcher(fetcher.DefaultDynamicConfig())
defer d.Close()

resp, _ := d.Get("https://spa-example.com")
fmt.Println(resp.MustCSS(".content").First().AllText())
```

### Adaptive Similarity Algorithm

The similarity scorer compares elements across 6 dimensions:

| Dimension | Weight | Method |
|-----------|--------|--------|
| Tag name | 25% | Exact match |
| Text content | 25% | LCS ratio |
| Attributes | 20% | Key-value intersection |
| DOM path | 15% | LCS ratio |
| Sibling index | 10% | Proximity score |
| Parent tag | 5% | Exact match |

### Dependencies

| Library | Purpose |
|---------|---------|
| `golang.org/x/net/html` | HTML parsing |
| `github.com/andybalholm/cascadia` | CSS3 selector engine |
| `github.com/antchfx/htmlquery` | XPath engine |
| `github.com/playwright-community/playwright-go` | Browser automation |

### License

MIT
