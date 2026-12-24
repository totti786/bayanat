// Package rates converts amounts between currencies for the overview. Rates
// come from open.er-api.com, are kept between restarts and never hold up a page
// for long.
package rates

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/totti786/bayanat/internal/money"
)

const (
	fresh = 12 * time.Hour
	wait  = 2 * time.Second
)

// Cache is where rates are kept.
type Cache interface {
	Setting(ctx context.Context, key string) (string, error)
	SetSetting(ctx context.Context, key, value string) error
}

// Source loads and caches rates.
type Source struct {
	Cache  Cache
	URL    string // overridden in tests
	mu     sync.Mutex
	tables map[string]*Table
	busy   map[string]chan struct{}
}

// Table holds how much of each currency one unit of Base buys.
type Table struct {
	Base  string             `json:"base"`
	At    time.Time          `json:"at"`
	Rates map[string]float64 `json:"rates"`
}

// Convert turns minor units of one currency into minor units of the table's
// base. ok is false when the rate is not known.
func (t *Table) Convert(minor int64, from string) (int64, bool) {
	if t == nil {
		return 0, false
	}
	if from == t.Base {
		return minor, true
	}
	r := t.Rates[from]
	if r <= 0 {
		return 0, false
	}
	return money.Round(float64(minor) / float64(money.Pow10(from)) / r * float64(money.Pow10(t.Base))), true
}

// For returns rates into base. It waits briefly when there are none yet, and
// refreshes old ones in the background. Without any it knows only base itself.
func (s *Source) For(ctx context.Context, base string) *Table {
	s.mu.Lock()
	if s.tables == nil {
		s.tables, s.busy = map[string]*Table{}, map[string]chan struct{}{}
	}
	t := s.tables[base]
	if t == nil {
		if v, err := s.Cache.Setting(ctx, "rates:"+base); err == nil && v != "" && json.Unmarshal([]byte(v), &t) == nil {
			s.tables[base] = t
		}
	}
	if t != nil && time.Since(t.At) < fresh {
		s.mu.Unlock()
		return t
	}
	done := s.busy[base]
	if done == nil {
		done = make(chan struct{})
		s.busy[base] = done
		go s.refresh(base, done)
	}
	s.mu.Unlock()
	if t != nil {
		return t
	}
	select {
	case <-done:
	case <-time.After(wait):
	case <-ctx.Done():
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if t := s.tables[base]; t != nil {
		return t
	}
	return &Table{Base: base}
}

func (s *Source) refresh(base string, done chan struct{}) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	t, err := s.fetch(ctx, base)
	if err != nil {
		slog.Warn("exchange rates are unavailable", "base", base, "error", err)
		t = nil
	}
	s.mu.Lock()
	switch {
	case t != nil:
		s.tables[base] = t
	case s.tables[base] != nil:
		// Keep old rates and try again in an hour.
		old := *s.tables[base]
		old.At = time.Now().Add(time.Hour - fresh)
		s.tables[base] = &old
	default:
		s.tables[base] = &Table{Base: base, At: time.Now().Add(5*time.Minute - fresh)}
	}
	delete(s.busy, base)
	s.mu.Unlock()
	close(done)
	if t != nil {
		if b, err := json.Marshal(t); err == nil {
			s.Cache.SetSetting(ctx, "rates:"+base, string(b))
		}
	}
}

func (s *Source) fetch(ctx context.Context, base string) (*Table, error) {
	u := s.URL
	if u == "" {
		u = "https://open.er-api.com/v6/latest/"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u+url.PathEscape(base), nil)
	if err != nil {
		return nil, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var v struct {
		Result string             `json:"result"`
		Rates  map[string]float64 `json:"rates"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&v); err != nil {
		return nil, err
	}
	if v.Result != "success" || len(v.Rates) == 0 {
		return nil, fmt.Errorf("%s: %q", res.Status, v.Result)
	}
	return &Table{Base: base, At: time.Now(), Rates: v.Rates}, nil
}
