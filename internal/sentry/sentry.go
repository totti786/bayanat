// Package sentry reports errors to Sentry, without its SDK.
package sentry

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Report sends an error in the background. It does nothing without a DSN and
// never fails.
func Report(dsn, source string, err error, extra map[string]string) {
	u, perr := url.Parse(dsn)
	if dsn == "" || perr != nil || u.User == nil {
		return
	}
	id := make([]byte, 16)
	rand.Read(id)
	now := time.Now().UTC().Format(time.RFC3339)
	event, _ := json.Marshal(map[string]any{
		"event_id": hex.EncodeToString(id), "timestamp": now, "platform": "go", "level": "error", "logger": source,
		"exception": map[string]any{"values": []any{map[string]any{"type": source, "value": err.Error()}}}, "extra": extra,
	})
	head, _ := json.Marshal(map[string]string{"event_id": hex.EncodeToString(id), "sent_at": now})
	body := append(append(head, "\n{\"type\":\"event\"}\n"...), event...)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.Scheme+"://"+u.Host+"/api"+strings.TrimRight(u.Path, "/")+"/envelope/", bytes.NewReader(body))
		if err != nil {
			return
		}
		req.Header.Set("Content-Type", "application/x-sentry-envelope")
		req.Header.Set("X-Sentry-Auth", "Sentry sentry_version=7, sentry_client=bayanat/2, sentry_key="+u.User.Username())
		if res, err := http.DefaultClient.Do(req); err == nil {
			res.Body.Close()
		}
	}()
}
