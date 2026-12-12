package billing

import (
	"context"
	"log"
	"time"
)

// Watcher periodically inspects all active sessions to enforce real-time expiration,
// quota exhaustion auto-kick, and stale/orphan session cleanup (classic IBSng Session Reaper).
type Watcher struct {
	Engine       *Engine
	Interval     time.Duration
	StaleTimeout time.Duration
}

func (w *Watcher) Start(ctx context.Context) {
	if w.Interval <= 0 {
		w.Interval = 10 * time.Second
	}
	if w.StaleTimeout <= 0 {
		w.StaleTimeout = 10 * time.Minute
	}

	ticker := time.NewTicker(w.Interval)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				w.sweep(ctx)
			}
		}
	}()
	log.Printf("[WATCHER] Session reaper started (interval=%s, stale=%s)", w.Interval, w.StaleTimeout)
}

func (w *Watcher) sweep(ctx context.Context) {
	sessions, err := w.Engine.Store.ListActiveSessions(ctx)
	if err != nil {
		return
	}
	now := time.Now()
	for _, sess := range sessions {
		// 1. Stale session check (no interim-update received within StaleTimeout)
		if now.Sub(sess.LastUpdateAt) > w.StaleTimeout {
			log.Printf("[WATCHER] closing stale session user=%q ras=%s last_update=%s", sess.Username, sess.RASName, sess.LastUpdateAt.Format(time.RFC3339))
			_ = w.Engine.Store.DeleteActiveSession(ctx, sess.AcctUniqueID)
			cdr := sessionToCDR(sess, "Lost-Service (Stale)")
			_ = w.Engine.Store.AppendConnectionLog(ctx, cdr)
			w.Engine.emit("session_stale_closed", cdr)
			continue
		}

		// 2. Real-time expiration / quota enforcement
		if sess.UserID == "" {
			continue
		}
		user, err := w.Engine.Store.GetUser(ctx, sess.UserID)
		if err != nil {
			continue
		}
		grp, plan := w.Engine.resolveGroupAndPlan(ctx, user)
		if shouldKick, reason := w.Engine.ShouldKickUser(user, grp, plan, now); shouldKick {
			log.Printf("[WATCHER] kicking user=%q reason=%s", user.Username, reason)
			kickCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			_ = w.Engine.KickSession(kickCtx, sess, reason)
			cancel()
		}
	}
}
