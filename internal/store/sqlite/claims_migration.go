package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
)

// The Go step of 0023_issue_claim.sql: claims from the texts agents wrote in
// the workspace attribute "Claimed by".

// oldClaim is an open issue's text, as stored.
type oldClaim struct{ org, issue, value, updated string }

// convertClaims gives every open, live issue with a "Claimed by" text the
// claim it says. It changes nothing else, and no text makes it fail.
func convertClaims(ctx context.Context, tx *sql.Tx) error {
	olds, err := queryRows(ctx, tx, func(row scanner) (oldClaim, error) {
		var o oldClaim
		err := row.Scan(&o.org, &o.issue, &o.value, &o.updated)
		return o, err
	}, `SELECT i.org_id, i.issue_id, a.value, i.updated_at
		  FROM issue_attr a
		  JOIN attribute_def d ON d.attr_id = a.attr_id
		  JOIN issue i ON i.issue_id = a.issue_id
		  JOIN status s ON s.status_id = i.status_id
		  JOIN project p ON p.project_id = i.project_id
		  JOIN workspace w ON w.workspace_id = p.workspace_id
		 WHERE d.level = 'workspace' AND d.type = 'text' AND lower(trim(d.name)) = 'claimed by'
		   AND d.scope_id = p.workspace_id AND s.category <> 'done'
		   AND i.trash_unit_id IS NULL AND p.trash_unit_id IS NULL AND w.trash_unit_id IS NULL
		 ORDER BY i.issue_id, a.attr_id`)
	if err != nil {
		return err
	}
	at := time.Now().UTC()
	for _, o := range olds {
		var text string
		if json.Unmarshal([]byte(o.value), &text) != nil {
			continue // Not a text: it names nobody.
		}
		updated, err := parseTime(o.updated)
		if err != nil {
			return err
		}
		agent, place, claimed := readOldClaim(text, updated, at)
		if agent == "" {
			continue
		}
		// The text doesn't say when its agent last wrote. The issue's last
		// change may have been the agent's, so it counts as one: a claim that
		// wrongly looks active does less harm than one that wrongly looks quiet.
		written := updated
		if claimed.After(written) {
			written = claimed
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO issue_claim (org_id, issue_id, user_id, user_name, actor_kind, agent, place, claimed_at, last_write_at)
			VALUES (?, ?, '', '', 'agent', ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
			o.org, o.issue, agent, place, fmtTime(claimed), fmtTime(written)); err != nil {
			return err
		}
	}
	return nil
}

// oldClaimTimes are the ways the texts write their time.
var oldClaimTimes = []string{"2006-01-02 15:04 UTC", "2006-01-02 15:04:05 UTC", time.RFC3339, "2006-01-02T15:04Z07:00"}

// readOldClaim splits "<client> on <machine>, <place>, <time>". A text that
// isn't written so is the identifier as a whole, claimed when the issue last
// changed. So is one with a time after at: it would never become quiet.
func readOldClaim(text string, updated, at time.Time) (agent, place string, claimed time.Time) {
	first, last := strings.Index(text, ","), strings.LastIndex(text, ",")
	if first >= 0 {
		agent = issues.CleanAgent(text[:first])
		for _, layout := range oldClaimTimes {
			t, err := time.Parse(layout, strings.TrimSpace(text[last+1:]))
			if err != nil || agent == "" || t.After(at) {
				continue
			}
			if last > first {
				place = issues.CutPlace(text[first+1 : last])
			}
			return agent, place, t.UTC()
		}
	}
	return issues.CleanAgent(text), "", updated
}
