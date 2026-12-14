package main

import (
	"net/http"
	"strings"
	"time"

	// Containers without system zoneinfo would silently fall back to UTC and
	// switch the daily image at 08:00 in Asia/Shanghai; embed a fallback copy.
	_ "time/tzdata"
)

// Daily image: one image for the whole site per local day (TZ). The midnight
// timer and reads share one idempotent selection, including after downtime.
// Every eligible image appears once per round in random order
// before the order is reshuffled; images added mid-round join the current
// round and deleted ones simply drop out. Administrators can skip ahead.
// Private images and tags whose external links are disabled are excluded, so
// guests, users and personal-token clients all see the same image.

func (a *App) dailyNow() time.Time {
	if a.dailyClock != nil {
		return a.dailyClock()
	}
	return time.Now()
}

func nextLocalMidnight(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, t.Location())
}

func (a *App) untilDailySwitch() time.Duration {
	now := a.dailyNow()
	return nextLocalMidnight(now).Sub(now)
}

func dailyEligible(s map[string]string) (string, []any) {
	where, args := []string{"COALESCE(i.tag,'')!=?"}, []any{privateTag}
	for _, tag := range disabledTags(s) {
		where = append(where, "COALESCE(i.tag,'')!=?")
		args = append(args, tag)
	}
	return strings.Join(where, " AND "), args
}

type dailyOptions struct {
	skip     bool
	current  string // image displayed when the administrator clicked
	withInfo bool
	user     M
}

// Read the clock once under the lock so a midnight or concurrent skip cannot
// put the old image and the next day's schedule/progress in the same response.
func (a *App) dailySnapshot(s map[string]string, opts dailyOptions) (M, M) {
	a.dailyMu.Lock()
	defer a.dailyMu.Unlock()
	now := a.dailyNow()
	row, state := a.dailyPick(s, opts, now)
	if row == nil || !opts.withInfo {
		return row, nil
	}
	return row, a.dailyInfo(s, state, opts.user, now)
}

// dailyPick returns today's image and the rotation state. It advances when the
// local day has changed, when the current image is no longer eligible
// (deleted, made private, or its tag lost external links), or when skip is
// set. It returns a nil image when nothing qualifies.
func (a *App) dailyPick(s map[string]string, opts dailyOptions, now time.Time) (M, M) {
	today := now.Format("2006-01-02")
	where, args := dailyEligible(s)
	with := func(extra ...any) []any { return append(append([]any{}, args...), extra...) }
	state := a.one("SELECT * FROM daily_state WHERE id=1")
	sameDay := state != nil && str(state["day"]) == today
	// Never skip an unseen replacement after another tab or the timer advanced.
	skip := opts.skip && sameDay && (opts.current == "" || opts.current == str(state["image_id"]))
	if sameDay && !skip {
		if row := a.one("SELECT i.* FROM images i WHERE "+where+" AND i.id=?", with(state["image_id"])...); row != nil {
			return row, state
		}
	}
	round, last, skips := int64(1), "", int64(0)
	if state != nil {
		round, last = max(1, num(state["round"])), str(state["image_id"])
	}
	if sameDay {
		// A replacement for a vanished image is not counted as a manual skip.
		skips = num(state["skips"])
		if skip {
			skips++
		}
	}
	row := a.one("SELECT i.* FROM images i WHERE "+where+" AND i.id NOT IN (SELECT image_id FROM daily_seen) ORDER BY RANDOM() LIMIT 1", args...)
	reshuffle := row == nil
	if reshuffle {
		// Every eligible image has appeared this round. Start a new round and
		// avoid opening it with the image that just closed the previous one.
		row = a.one("SELECT i.* FROM images i WHERE "+where+" AND i.id!=? ORDER BY RANDOM() LIMIT 1", with(last)...)
		if row == nil {
			row = a.one("SELECT i.* FROM images i WHERE "+where+" ORDER BY RANDOM() LIMIT 1", args...)
		}
		if row == nil {
			return nil, state
		}
		if skip && str(row["id"]) == last {
			fail(http.StatusConflict, "图库只有一张可用图片")
		}
		if state != nil {
			round++
		}
	}
	stamp := now.UTC().Format(time.RFC3339)
	tx, e := a.db.Begin()
	must(e)
	defer tx.Rollback()
	if reshuffle {
		_, e = tx.Exec("DELETE FROM daily_seen")
		must(e)
	}
	_, e = tx.Exec("INSERT INTO daily_seen(image_id,shown_at) VALUES(?,?) ON CONFLICT(image_id) DO UPDATE SET shown_at=excluded.shown_at", row["id"], stamp)
	must(e)
	_, e = tx.Exec("INSERT INTO daily_state(id,day,image_id,round,skips,updated_at) VALUES(1,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET day=excluded.day,image_id=excluded.image_id,round=excluded.round,skips=excluded.skips,updated_at=excluded.updated_at", today, row["id"], round, skips, stamp)
	must(e)
	must(tx.Commit())
	return row, M{"day": today, "image_id": row["id"], "round": round, "skips": skips, "updated_at": stamp}
}

// dailyInfo describes the rotation for the JSON response. shown counts the
// still-eligible images already used this round, including today's.
func (a *App) dailyInfo(s map[string]string, state, u M, now time.Time) M {
	where, args := dailyEligible(s)
	c := a.one("SELECT COUNT(*) AS total,COALESCE(SUM(CASE WHEN i.id IN (SELECT image_id FROM daily_seen) THEN 1 ELSE 0 END),0) AS shown FROM images i WHERE "+where, args...)
	total, shown := num(c["total"]), num(c["shown"])
	return M{"date": str(state["day"]), "round": num(state["round"]), "position": shown, "total": total, "remaining": max(0, total-shown),
		"skips": num(state["skips"]), "serverTime": now.Format(time.RFC3339), "nextSwitchAt": nextLocalMidnight(now).Format(time.RFC3339),
		"canSkip": u != nil && u["role"] == "admin"}
}

// daily serves GET /api/daily (JSON), GET /api/daily/image (302) and the
// administrator-only POST /api/daily/next. Access follows the random API:
// public when the site is public and external links are on, otherwise a
// login or a personal read-only token.
func (a *App) daily(w http.ResponseWriter, r *http.Request, skip bool) {
	s := a.settings()
	u := a.randomRequestUser(r)
	if skip {
		u = a.require(r, true)
	} else if s["site_public"] != "1" && u == nil {
		a.require(r, false)
	}
	if u == nil && s["external_links_enabled"] != "1" {
		fail(403, "每日一图公开外链已关闭")
	}
	redirect := r.URL.Path == "/api/daily/image" || (!skip && truth(r.URL.Query().Get("redirect")))
	row, info := a.dailySnapshot(s, dailyOptions{
		skip: skip, current: r.URL.Query().Get("current"), withInfo: !redirect, user: u,
	})
	if row == nil {
		fail(404, "no images")
	}
	var extra M
	if info != nil {
		extra = M{"daily": info}
	}
	a.serveImageRow(w, r, row, u, s, redirect, extra)
}
