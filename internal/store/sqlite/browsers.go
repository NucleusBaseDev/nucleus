package sqlite

import (
	"context"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Browsers remembered for a user at sign-in (org.BrowserPort and
// org.BrowserStore).

func (p orgInstanceSQL) RememberBrowser(ctx context.Context, b org.Browser) error {
	_, err := p.q.ExecContext(ctx,
		`INSERT INTO user_browsers (browser_hash, user_id, created_at, last_sign_in_at) VALUES (?, ?, ?, ?)
		 ON CONFLICT (browser_hash) DO UPDATE SET last_sign_in_at = excluded.last_sign_in_at WHERE user_id = excluded.user_id`,
		b.Hash, b.UserID, fmtTime(b.CreatedAt), fmtTime(b.LastSignInAt))
	return err
}

func (p orgInstanceSQL) DeleteExpiredBrowsers(ctx context.Context, userID string, before time.Time) error {
	_, err := p.q.ExecContext(ctx,
		`DELETE FROM user_browsers WHERE user_id = ? AND last_sign_in_at <= ?`, userID, fmtTime(before))
	return err
}

func (p orgInstanceSQL) DeleteOldestBrowsers(ctx context.Context, userID, currentHash string, keep int) error {
	_, err := p.q.ExecContext(ctx,
		`DELETE FROM user_browsers
		  WHERE user_id = ?1 AND browser_hash <> ?2 AND browser_hash NOT IN (
		        SELECT browser_hash FROM user_browsers
		         WHERE user_id = ?1 AND browser_hash <> ?2
		         ORDER BY last_sign_in_at DESC, browser_hash LIMIT ?3)`,
		userID, currentHash, keep)
	return err
}

func (p orgInstanceSQL) DeleteUserBrowsers(ctx context.Context, userID, keepHash string) error {
	_, err := p.q.ExecContext(ctx,
		`DELETE FROM user_browsers WHERE user_id = ? AND browser_hash <> ?`, userID, keepHash)
	return err
}

func (s OrgStore) BrowserRemembered(ctx context.Context, hash, usernameFold string, after time.Time) (bool, error) {
	var ok bool
	err := s.m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		return q.QueryRowContext(ctx, `
			SELECT EXISTS (SELECT 1 FROM user_browsers b JOIN users u ON u.user_id = b.user_id
			 WHERE b.browser_hash = ? AND b.last_sign_in_at > ? AND u.username_fold = ? AND u.deactivated_at IS NULL)`,
			hash, fmtTime(after), usernameFold).Scan(&ok)
	})
	return ok, err
}
