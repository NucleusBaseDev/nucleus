package http

import (
	"fmt"
	"testing"
	"time"
)

func TestLimiterEvictsIdleKeysPastTheCap(t *testing.T) {
	l := newLimiter()
	l.maxKeys = 50
	now := time.Now()
	// A locked key and a recently failing key.
	for range limitFailures {
		l.reserve(now, "u:locked")
		l.fail(now, "u:locked")
	}
	// Many old one-failure keys, then a recent one.
	for i := range 200 {
		k := fmt.Sprintf("ip:%d", i)
		l.reserve(now.Add(-10*time.Minute), k)
		l.fail(now.Add(-10*time.Minute), k)
	}
	l.reserve(now, "u:recent")
	l.fail(now, "u:recent")
	// The next reservation evicts down to the cap.
	l.reserve(now, "ip:new")
	if len(l.keys) > l.maxKeys {
		t.Fatalf("keys = %d, cap %d", len(l.keys), l.maxKeys)
	}
	if _, ok := l.reserve(now, "u:locked"); ok {
		t.Fatal("locked key was evicted")
	}
	if e := l.keys["u:recent"]; e == nil || len(e.failures) != 1 {
		t.Fatal("recent key was evicted")
	}
	if e := l.keys["ip:new"]; e == nil || e.inFlight != 1 {
		t.Fatal("in-flight key was evicted")
	}
}

func TestLimiterCountsInFlight(t *testing.T) {
	l := newLimiter()
	now := time.Now()
	for i := range limitFailures {
		if _, ok := l.reserve(now, "u:a"); !ok {
			t.Fatalf("reserve %d refused", i)
		}
	}
	wait, ok := l.reserve(now, "u:a")
	if ok || wait != inFlightRetry {
		t.Fatalf("sixth in flight: %v %v", wait, ok)
	}
	l.release(now, "u:a")
	if _, ok := l.reserve(now, "u:a"); !ok {
		t.Fatal("released slot not reusable")
	}
}
