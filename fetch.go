package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

var client = &http.Client{Timeout: 30 * time.Second}

// limiter caps concurrent requests to a host and spaces out their starts
type limiter struct {
	sem  chan struct{}
	gap  time.Duration
	mu   sync.Mutex
	next time.Time
}

func newLimiter(conc int, gap time.Duration) *limiter {
	return &limiter{sem: make(chan struct{}, conc), gap: gap}
}

func (l *limiter) acquire(ctx context.Context) error {
	select {
	case l.sem <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	l.mu.Lock()
	wait := time.Until(l.next)
	if wait < 0 {
		wait = 0
	}
	l.next = time.Now().Add(wait + l.gap)
	l.mu.Unlock()
	select {
	case <-time.After(wait):
		return nil
	case <-ctx.Done():
		<-l.sem
		return ctx.Err()
	}
}

func (l *limiter) release() { <-l.sem }

// hosts matching a suffix share one limiter, workday tenants all sit behind the same edge
var hostRules = []struct {
	suffix string
	conc   int
	gap    time.Duration
}{
	{"myworkdayjobs.com", 3, 300 * time.Millisecond},
	{"icims.com", 2, 500 * time.Millisecond},
	{"boards-api.greenhouse.io", 4, 150 * time.Millisecond},
	{"apply.workable.com", 2, 400 * time.Millisecond},
	{"api.smartrecruiters.com", 4, 100 * time.Millisecond},
	{"ntfy.sh", 1, 500 * time.Millisecond},
}

var (
	limitersMu sync.Mutex
	limiters   = map[string]*limiter{}
)

func limiterFor(host string) *limiter {
	key, conc, gap := host, 6, time.Duration(0)
	for _, r := range hostRules {
		if strings.HasSuffix(host, r.suffix) {
			key, conc, gap = r.suffix, r.conc, r.gap
			break
		}
	}
	limitersMu.Lock()
	defer limitersMu.Unlock()
	if l, ok := limiters[key]; ok {
		return l
	}
	l := newLimiter(conc, gap)
	limiters[key] = l
	return l
}

type httpError struct{ code int }

func (e httpError) Error() string { return fmt.Sprintf("HTTP %d", e.code) }

// do sends a request through the host limiter and retries 429 and 5xx with backoff
func do(ctx context.Context, method, rawURL string, body []byte, headers map[string]string) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	l := limiterFor(u.Host)
	for attempt := 0; ; attempt++ {
		if err := l.acquire(ctx); err != nil {
			return nil, err
		}
		req, _ := http.NewRequestWithContext(ctx, method, rawURL, bytes.NewReader(body))
		req.Header.Set("User-Agent", "job-scanner/1.0")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := client.Do(req)
		var data []byte
		if err == nil {
			data, err = io.ReadAll(resp.Body)
			resp.Body.Close()
		}
		l.release()

		retry := attempt < 3
		switch {
		case err != nil:
			if !retry || ctx.Err() != nil {
				return nil, err
			}
			sleep(ctx, time.Duration(attempt+1)*2*time.Second)
		case resp.StatusCode == 429 || resp.StatusCode >= 500:
			if !retry {
				return nil, httpError{resp.StatusCode}
			}
			wait := time.Duration(attempt+1) * 5 * time.Second
			if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 && s < 120 {
				wait = time.Duration(s) * time.Second
			}
			sleep(ctx, wait)
		case resp.StatusCode >= 400:
			return nil, httpError{resp.StatusCode}
		default:
			return data, nil
		}
	}
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-time.After(d):
	case <-ctx.Done():
	}
}

func getJSON(ctx context.Context, rawURL string, out any) error {
	data, err := do(ctx, "GET", rawURL, nil, nil)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, out)
}

func postJSON(ctx context.Context, rawURL string, in, out any) error {
	body, _ := json.Marshal(in)
	data, err := do(ctx, "POST", rawURL, body, nil)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, out)
}
