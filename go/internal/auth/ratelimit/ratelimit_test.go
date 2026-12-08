package ratelimit

import (
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	l := New(3, time.Minute)
	l.SetClock(func() time.Time { return now })
	for i := range 3 {
		if ok, _ := l.Allow("ip:1", "acct:a"); !ok {
			t.Fatalf("attempt %d refused", i+1)
		}
	}
	ok, retry := l.Allow("ip:1", "acct:a")
	if ok || retry != time.Minute {
		t.Fatalf("4th attempt: ok=%v retry=%v; want refused, 1m", ok, retry)
	}
	if ok, _ := l.Allow("ip:2", "acct:b"); !ok {
		t.Fatal("other keys must not be limited")
	}
	if ok, _ := l.Allow("ip:3", "acct:a"); ok {
		t.Fatal("account key must be limited from another IP")
	}
	if blocked, _ := l.Blocked("ip:9", "acct:a"); !blocked {
		t.Fatal("Blocked must report the exhausted account key")
	}
	if blocked, _ := l.Blocked("ip:9", "acct:z"); blocked {
		t.Fatal("unused keys are not blocked")
	}
	now = now.Add(time.Minute)
	if ok, _ := l.Allow("ip:1", "acct:a"); !ok {
		t.Fatal("new window must allow")
	}
}
