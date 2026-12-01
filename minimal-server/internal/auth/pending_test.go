package auth

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestPendingMapSingleUseAndExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newPendingMap[string](2, time.Minute)

		if !m.put("k1", "v1") {
			t.Fatal("put k1 failed")
		}
		if v, ok := m.peek("k1"); !ok || v != "v1" {
			t.Fatalf("peek = (%q, %v), want (v1, true)", v, ok)
		}
		if v, ok := m.take("k1"); !ok || v != "v1" {
			t.Fatalf("take = (%q, %v), want (v1, true)", v, ok)
		}
		if _, ok := m.take("k1"); ok {
			t.Fatal("second take succeeded; expected single-use")
		}

		m.put("k2", "v2")
		time.Sleep(time.Minute)
		if _, ok := m.peek("k2"); ok {
			t.Fatal("expired entry returned by peek")
		}
	})
}

func TestPendingMapEvictsExpiredWhenFull(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newPendingMap[string](1, time.Minute)

		if !m.put("k1", "v1") {
			t.Fatal("put k1 failed")
		}
		if m.put("k2", "v2") {
			t.Fatal("put k2 succeeded past limit")
		}
		time.Sleep(time.Minute)
		if !m.put("k2", "v2") {
			t.Fatal("put k2 failed after k1 expired")
		}
	})
}
