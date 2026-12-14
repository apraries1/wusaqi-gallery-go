package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// dailyFixture returns an app with n eligible images and a controllable clock
// in Asia/Shanghai. Rate limiting is off so long simulations stay deterministic.
func dailyFixture(t *testing.T, n int) (*App, func(time.Time)) {
	t.Helper()
	a := testApp(t)
	a.updateSettings(map[string]string{"rate_limit": "0"})
	shanghai, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	now := time.Date(2026, 12, 11, 9, 0, 0, 0, shanghai)
	a.dailyClock = func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	for i := 0; i < n; i++ {
		privacyImage(a, fmt.Sprintf("img%02d", i), "")
	}
	return a, func(v time.Time) { mu.Lock(); now = v; mu.Unlock() }
}
func dailyGet(t *testing.T, a *App, method, path, token string) (string, M) {
	t.Helper()
	w := privacyRequest(a, method, path, "", token)
	if w.Code != 200 {
		t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
	}
	var data M
	if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	info, _ := data["daily"].(M)
	if info == nil {
		t.Fatal("daily rotation info missing")
	}
	return str(data["id"]), info
}

func TestDailyImageIsFixedPerDayAndRoundsNeverRepeat(t *testing.T) {
	const n = 6
	a, set := dailyFixture(t, n)
	day := time.Date(2026, 12, 11, 9, 0, 0, 0, a.dailyNow().Location())
	last := ""
	for round := int64(1); round <= 3; round++ {
		seen := map[string]bool{}
		for i := 0; i < n; i++ {
			set(day)
			id, info := dailyGet(t, a, "GET", "/api/daily", "")
			set(day.Add(14 * time.Hour)) // later the same local day
			if again, _ := dailyGet(t, a, "GET", "/api/daily", ""); again != id {
				t.Fatal("daily image changed within the same day")
			}
			if seen[id] {
				t.Fatalf("round %d repeated %s", round, id)
			}
			if i == 0 && id == last {
				t.Fatal("a new round opened with the previous day's image")
			}
			seen[id] = true
			if num(info["round"]) != round || num(info["position"]) != int64(i+1) || num(info["total"]) != n || num(info["remaining"]) != int64(n-i-1) {
				t.Fatalf("unexpected progress %v", info)
			}
			last = id
			day = day.AddDate(0, 0, 1)
		}
		if len(seen) != n {
			t.Fatalf("round %d covered %d of %d images", round, len(seen), n)
		}
	}
}

func TestDailyImageSwitchesAtLocalMidnight(t *testing.T) {
	a, set := dailyFixture(t, 3)
	loc := a.dailyNow().Location()
	set(time.Date(2026, 12, 11, 23, 59, 59, 0, loc))
	first, info := dailyGet(t, a, "GET", "/api/daily", "")
	if info["date"] != "2026-12-11" || info["nextSwitchAt"] != "2026-12-12T00:00:00+08:00" || info["serverTime"] != "2026-12-11T23:59:59+08:00" {
		t.Fatalf("unexpected schedule %v", info)
	}
	// 16:00 UTC is already midnight in Asia/Shanghai: the local day decides.
	set(time.Date(2026, 12, 11, 16, 0, 0, 0, time.UTC).In(loc))
	second, info := dailyGet(t, a, "GET", "/api/daily", "")
	if second == first || info["date"] != "2026-12-12" || info["nextSwitchAt"] != "2026-12-13T00:00:00+08:00" {
		t.Fatalf("image did not switch at local midnight: %v", info)
	}
	// If the server was down, the next visit picks once without replaying missed days.
	set(time.Date(2026, 12, 15, 8, 0, 0, 0, loc))
	if _, info = dailyGet(t, a, "GET", "/api/daily", ""); info["date"] != "2026-12-15" || num(info["position"]) != 3 {
		t.Fatalf("skipped calendar days consumed images: %v", info)
	}
}

func TestDailySkipIsAdminOnlySharedAndStaysWithinRound(t *testing.T) {
	a, set := dailyFixture(t, 4)
	privacySession(a, "admin", "admin-token")
	a.insert("users", M{"id": "member", "username": "member", "pwd": "unused", "role": "user", "created_at": nowISO()})
	privacySession(a, "member", "member-token")
	first, info := dailyGet(t, a, "GET", "/api/daily", "member-token")
	if info["canSkip"] != false {
		t.Fatal("ordinary user offered the shared skip")
	}
	personal := a.randomToken(a.one("SELECT * FROM users WHERE id='admin'"))
	for token, want := range map[string]int{"": 401, "member-token": 403} {
		if got := privacyRequest(a, "POST", "/api/daily/next", "", token).Code; got != want {
			t.Fatalf("skip with %q returned %d, want %d", token, got, want)
		}
	}
	if privacyRequest(a, "POST", "/api/daily/next?token="+personal, "", "").Code != 401 {
		t.Fatal("read-only personal token changed the daily image")
	}
	if privacyRequest(a, "GET", "/api/daily/next", "", "admin-token").Code != 404 {
		t.Fatal("skip reachable without POST")
	}
	seen := map[string]bool{first: true}
	current := first
	for i := 1; i < 4; i++ {
		id, info := dailyGet(t, a, "POST", "/api/daily/next", "admin-token")
		if seen[id] || num(info["skips"]) != int64(i) || num(info["position"]) != int64(i+1) || info["canSkip"] != true {
			t.Fatalf("skip %d returned %s with %v", i, id, info)
		}
		if shared, _ := dailyGet(t, a, "GET", "/api/daily", ""); shared != id {
			t.Fatal("skip did not change the site-wide image")
		}
		seen[id], current = true, id
	}
	id, info := dailyGet(t, a, "POST", "/api/daily/next", "admin-token")
	if id == current || num(info["round"]) != 2 || num(info["position"]) != 1 {
		t.Fatalf("exhausted round did not reshuffle: %s %v", id, info)
	}
	set(a.dailyNow().AddDate(0, 0, 1))
	if _, info = dailyGet(t, a, "GET", "/api/daily", ""); num(info["skips"]) != 0 || num(info["position"]) != 2 {
		t.Fatalf("new day kept skip count: %v", info)
	}
}

func TestDailyReplacesImagesThatBecomeIneligible(t *testing.T) {
	a, set := dailyFixture(t, 3)
	first, _ := dailyGet(t, a, "GET", "/api/daily", "")
	a.exec("UPDATE images SET tag=? WHERE id=?", privateTag, first)
	second, info := dailyGet(t, a, "GET", "/api/daily", "")
	if second == first || num(info["skips"]) != 0 || info["date"] != "2026-12-11" || num(info["total"]) != 2 {
		t.Fatalf("private image not replaced: %s %v", second, info)
	}
	a.updateSettings(map[string]string{"external_disabled_tags": `["风景"]`})
	a.exec("UPDATE images SET tag='风景' WHERE id=?", second)
	third, _ := dailyGet(t, a, "GET", "/api/daily", "")
	if third == first || third == second {
		t.Fatal("image with external links disabled stayed in rotation")
	}
	set(a.dailyNow().AddDate(0, 0, 1))
	if again, info := dailyGet(t, a, "GET", "/api/daily", ""); again != third || num(info["round"]) != 2 {
		t.Fatalf("only eligible image should open the next round: %s %v", again, info)
	}
	a.exec("DELETE FROM images WHERE id=?", third)
	if got := privacyRequest(a, "GET", "/api/daily", "", "").Code; got != 404 {
		t.Fatalf("empty rotation returned %d", got)
	}
}

func TestDailyNewImagesJoinTheCurrentRound(t *testing.T) {
	a, set := dailyFixture(t, 2)
	day := a.dailyNow()
	seen := map[string]bool{}
	id, _ := dailyGet(t, a, "GET", "/api/daily", "")
	seen[id] = true
	privacyImage(a, "late", "")
	for i := 1; i <= 2; i++ {
		set(day.AddDate(0, 0, i))
		id, info := dailyGet(t, a, "GET", "/api/daily", "")
		if seen[id] || num(info["round"]) != 1 || num(info["total"]) != 3 {
			t.Fatalf("day %d: %s %v", i, id, info)
		}
		seen[id] = true
	}
	if !seen["late"] {
		t.Fatal("image added mid-round was left out")
	}
}

func TestDailyFollowsRandomAccessRules(t *testing.T) {
	a, _ := dailyFixture(t, 0)
	if got := privacyRequest(a, "GET", "/api/daily", "", "").Code; got != 404 {
		t.Fatalf("empty library returned %d", got)
	}
	privacyImage(a, "visible", "cats")
	privacyImage(a, "hidden", privateTag)
	w := privacyRequest(a, "GET", "/api/daily/image", "", "")
	if w.Code != 302 || w.Header().Get("Cache-Control") != "no-store" || !strings.HasPrefix(w.Header().Get("Location"), "/compressed/visible.webp?") {
		t.Fatalf("public daily redirect: %d %v", w.Code, w.Header())
	}
	if loc := privacyRequest(a, "GET", "/api/daily/image?variant=original", "", "").Header().Get("Location"); !strings.HasPrefix(loc, "/files/visible.png?") {
		t.Fatalf("original variant redirect: %s", loc)
	}
	if loc := privacyRequest(a, "GET", "/api/daily?redirect=true", "", "").Header().Get("Location"); !strings.HasPrefix(loc, "/compressed/visible.webp?") {
		t.Fatalf("redirect=true not honoured: %s", loc)
	}
	a.updateSettings(map[string]string{"site_public": "0"})
	if got := privacyRequest(a, "GET", "/api/daily", "", "").Code; got != 401 {
		t.Fatalf("closed site served guests: %d", got)
	}
	token := a.randomToken(a.one("SELECT * FROM users WHERE id='admin'"))
	w = privacyRequest(a, "GET", "/api/daily/image?token="+token, "", "")
	if w.Code != 302 || !strings.HasPrefix(w.Header().Get("Location"), "/media/compressed/visible.webp?") || !strings.Contains(w.Header().Get("Location"), "random_token=") {
		t.Fatalf("personal daily link: %d %s", w.Code, w.Header().Get("Location"))
	}
	if privacyRequest(a, "GET", w.Header().Get("Location"), "", "").Code != 200 {
		t.Fatal("personal daily image depends on cookies")
	}
	if id, info := dailyGet(t, a, "GET", "/api/daily?token="+token, ""); id != "visible" || info["canSkip"] != false {
		t.Fatal("personal token must read but never skip")
	}
	a.updateSettings(map[string]string{"site_public": "1", "external_links_enabled": "0"})
	if got := privacyRequest(a, "GET", "/api/daily", "", "").Code; got != 403 {
		t.Fatalf("guest bypassed disabled external links: %d", got)
	}
	privacySession(a, "admin", "admin-token")
	if id, _ := dailyGet(t, a, "GET", "/api/daily?include_private=1", "admin-token"); id != "visible" {
		t.Fatal("private image entered the daily rotation")
	}
	a.updateSettings(map[string]string{"external_links_enabled": "1", "rate_limit": "2"})
	for i := 0; i < 2; i++ {
		privacyRequest(a, "GET", "/api/daily/image", "", "")
	}
	if got := privacyRequest(a, "GET", "/api/daily/image", "", "").Code; got != 429 {
		t.Fatalf("daily endpoint not rate limited: %d", got)
	}
}

func TestDailyConcurrentRequestsAdvanceOnce(t *testing.T) {
	a, set := dailyFixture(t, 5)
	dailyGet(t, a, "GET", "/api/daily", "")
	set(a.dailyNow().AddDate(0, 0, 1))
	ids := make([]string, 12)
	var wg sync.WaitGroup
	for i := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var data M
			if w := privacyRequest(a, "GET", "/api/daily", "", ""); w.Code == 200 && json.Unmarshal(w.Body.Bytes(), &data) == nil {
				ids[i] = str(data["id"])
			}
		}()
	}
	wg.Wait()
	for _, id := range ids {
		if id == "" || id != ids[0] {
			t.Fatalf("concurrent requests disagree: %v", ids)
		}
	}
	if got := a.count("SELECT COUNT(*) FROM daily_seen"); got != 2 {
		t.Fatalf("midnight advanced %d times", got-1)
	}
}
