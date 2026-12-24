package vat

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func TestPayload(t *testing.T) {
	const want = "ARvYtNix2YPYqSDYp9mE2YbZiNixIFRyYWRpbmcCDzMxMDEyMjM5MzUwMDAwMwMYMjAyNi0wOS0xN1QwMDowMDowMC4wMDBaBAcxMTUwLjAwBQYxNTAuMDA="
	got := Payload("شركة النور Trading", "310122393500003", "SAR", 115000, 15000, time.Date(2026, 9, 17, 0, 0, 0, 0, time.UTC))
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestPayloadLongName(t *testing.T) {
	raw, err := base64.StdEncoding.DecodeString(Payload(strings.Repeat("ش", 200), "1", "SAR", 1, 0, time.Unix(0, 0)))
	if err != nil {
		t.Fatal(err)
	}
	if n := int(raw[1]); n != 254 || raw[2+n] != 2 {
		t.Errorf("seller length %d, next tag %d", n, raw[2+n])
	}
}
