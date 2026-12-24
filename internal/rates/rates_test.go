package rates

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

type memory struct{ sync.Map }

func (m *memory) Setting(_ context.Context, k string) (string, error) {
	v, _ := m.Load(k)
	s, _ := v.(string)
	return s, nil
}
func (m *memory) SetSetting(_ context.Context, k, v string) error { m.Store(k, v); return nil }

func TestConvert(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		io.WriteString(w, `{"result":"success","rates":{"SAR":1,"USD":0.2667,"KWD":0.082,"JPY":40}}`)
	}))
	s := &Source{Cache: &memory{}, URL: srv.URL + "/"}
	tab := s.For(context.Background(), "SAR")
	for _, c := range []struct {
		minor int64
		from  string
		want  int64
		ok    bool
	}{
		{10000, "SAR", 10000, true}, {26670, "USD", 100000, true},
		{82000, "KWD", 100000, true}, // three decimals: 82 KWD is 1,000 SAR
		{4000, "JPY", 10000, true},   // none: 4,000 JPY is 100 SAR
		{100, "XXX", 0, false},
	} {
		if got, ok := tab.Convert(c.minor, c.from); got != c.want || ok != c.ok {
			t.Errorf("%d %s = %d %v, want %d %v", c.minor, c.from, got, ok, c.want, c.ok)
		}
	}
	s.For(context.Background(), "SAR")
	srv.Close()
	if calls != 1 {
		t.Errorf("fetched %d times", calls)
	}
	// Without rates nothing is guessed.
	if _, ok := s.For(context.Background(), "AED").Convert(1, "USD"); ok {
		t.Error("converted without a rate")
	}
	if v, ok := s.For(context.Background(), "AED").Convert(5, "AED"); !ok || v != 5 {
		t.Error("the same currency needs no rate")
	}
}
