package main

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDailyTimerAdvancesWithoutReaders(t *testing.T) {
	a, _ := dailyFixture(t, 4)
	first, _ := dailyGet(t, a, "GET", "/api/daily", "")
	midnight := nextLocalMidnight(a.dailyNow())
	var armed atomic.Bool
	a.dailyClock = func() time.Time {
		if !armed.Swap(true) {
			return midnight.Add(-time.Millisecond)
		}
		return midnight
	}
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		a.background()
	}()
	defer func() { close(a.stop); <-stopped }()

	// Inspect SQLite directly: a GET here could mask a missing timer.
	deadline := time.Now().Add(3 * time.Second)
	for {
		state := a.one("SELECT day,image_id FROM daily_state WHERE id=1")
		if state["day"] == midnight.Format(time.DateOnly) {
			next, info := dailyGet(t, a, "GET", "/api/daily", "")
			if next == first || next != state["image_id"] || num(info["position"]) != 2 {
				t.Fatalf("timer and first read disagreed: %s, %v, %v", first, state, info)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("midnight passed without a switch: %v", state)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestDailyStaleClickCannotSkipUnseenImage(t *testing.T) {
	a, set := dailyFixture(t, 4)
	privacySession(a, "admin", "admin-token")
	first, _ := dailyGet(t, a, "GET", "/api/daily", "")
	path := "/api/daily/next?current=" + first
	second, _ := dailyGet(t, a, "POST", path, "admin-token")
	retry, info := dailyGet(t, a, "POST", path, "admin-token")
	if second == first || retry != second || num(info["position"]) != 2 || num(info["skips"]) != 1 {
		t.Fatalf("duplicate click advanced twice: %s, %s, %v", second, retry, info)
	}
	set(nextLocalMidnight(a.dailyNow()))
	third, _ := dailyGet(t, a, "GET", "/api/daily", "")
	retry, info = dailyGet(t, a, "POST", "/api/daily/next?current="+second, "admin-token")
	if retry != third || num(info["position"]) != 3 || num(info["skips"]) != 0 {
		t.Fatalf("yesterday's page skipped today's image: %s, %s, %v", third, retry, info)
	}
}

func TestDailyRequestStraddlingMidnight(t *testing.T) {
	a, _ := dailyFixture(t, 3)
	midnight := nextLocalMidnight(a.dailyNow())
	calls := 0
	a.dailyClock = func() time.Time {
		calls++
		if calls == 1 {
			return midnight.Add(-time.Millisecond)
		}
		return midnight
	}
	_, info := dailyGet(t, a, "GET", "/api/daily", "")
	if !strings.HasPrefix(str(info["serverTime"]), str(info["date"])+"T") ||
		info["nextSwitchAt"] != midnight.Format(time.RFC3339) {
		t.Fatalf("response would leave yesterday's image on screen for a day: %v", info)
	}
}

func TestDailySoloSkipLeavesProgressAlone(t *testing.T) {
	a, _ := dailyFixture(t, 1)
	privacySession(a, "admin", "admin-token")
	first, before := dailyGet(t, a, "GET", "/api/daily", "")
	w := privacyRequest(a, "POST", "/api/daily/next", "", "admin-token")
	again, after := dailyGet(t, a, "GET", "/api/daily", "")
	if w.Code != 409 || first != again || before["round"] != after["round"] || before["skips"] != after["skips"] {
		t.Fatalf("skip with no alternative: HTTP %d, before=%v after=%v", w.Code, before, after)
	}
}

func TestDailyRestartAndMixedRotation(t *testing.T) {
	const size = 13
	a, set := dailyFixture(t, size)
	privacySession(a, "admin", "admin-token")
	now := a.dailyNow()
	last := ""
	for round := 1; round <= 8; round++ {
		seen := map[string]bool{}
		for i := 0; i < size; i++ {
			method, path, token := "GET", "/api/daily", ""
			if i%3 == 1 {
				method, path, token = "POST", "/api/daily/next", "admin-token"
			} else {
				now = now.AddDate(0, 0, 1)
				set(now)
			}
			id, info := dailyGet(t, a, method, path, token)
			if id == "" || id == last || seen[id] || num(info["round"]) != int64(round) || num(info["position"]) != int64(i+1) {
				t.Fatalf("round %d step %d: got %q, %v", round, i+1, id, info)
			}
			seen[id], last = true, id
			if i == size/2 {
				must(a.db.Close())
				restarted := newApp(a.data, a.web)
				restarted.dailyClock = a.dailyClock
				t.Cleanup(func() { restarted.db.Close() })
				a = restarted
			}
			again, same := dailyGet(t, a, "GET", "/api/daily", "")
			loc := privacyRequest(a, "GET", "/api/daily/image", "", "").Header().Get("Location")
			if again != id || same["position"] != info["position"] || !strings.HasPrefix(loc, "/compressed/"+id+".webp?") {
				t.Fatalf("inconsistent image %q / %q / %q, %v", id, again, loc, same)
			}
		}
	}
}
