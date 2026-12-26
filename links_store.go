package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"
)

// Where a request is, as whoever sent it reads it.
const (
	stateReceived = "received"
	stateHandled  = "handled"
	stateDone     = "done"
)

const (
	// draftDays and followDays are how long a private link works: after it was
	// saved, and after the request is done.
	draftDays  = 14
	followDays = 90

	maxDraftsForm    = 200
	maxDraftsNetwork = 20
	maxMessage       = 2000
	// tellLease is when the worker tells a card what the visitor's
	// own request did not.
	tellLease = 30 * time.Second
	// maxMessagesDay is for each side, and maxMessages for both.
	maxMessagesDay = 10
	maxMessages    = 200
)

// private is what a private link opens: answers that are not sent yet, or a
// request that was. Only the hash of its token is kept.
type private struct {
	id   int64
	form form
	// typed is nil for a request, and version that of the form it was typed in.
	typed   url.Values
	version int
	// ends is nil while nobody knows it.
	ends *time.Time

	card          string
	state         string
	sent          time.Time
	handled, done *time.Time
	email         string
}

func hashOf(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

var errNoLink = errors.New("no such private link")

const linkFrom = `{prefix}_links l JOIN {prefix}_forms f ON f.id = l.form_id LEFT JOIN {prefix}_answers a ON a.id = l.answer_id`

// linkEnds is null for a request that is not done, of a form that keeps its
// answers until they are erased. With another, the link ends with the answer.
var linkEnds = fmt.Sprintf(`CASE WHEN l.answer_id IS NULL THEN l.saved_at + interval '%d days' ELSE LEAST(l.done_at + interval '%d days',
	a.sent_at + CASE f.keep_for WHEN '%s' THEN interval '30 days' WHEN '%s' THEN interval '1 year' END) END`, draftDays, followDays, keepMonth, keepYear)

var linkLives = `COALESCE(` + linkEnds + ` > now(), true)`

var linkColumns = formColumns + `, l.id, l.typed, l.version, ` + linkEnds + `, COALESCE(a.card_id, ''), l.state, COALESCE(a.sent_at, l.saved_at),
	l.handled_at, l.done_at, COALESCE(a.said->>'email', '')`

func scanLink(row pgx.Row) (p private, err error) {
	p.form, err = scanForm(row, &p.id, &p.typed, &p.version, &p.ends, &p.card, &p.state, &p.sent, &p.handled, &p.done, &p.email)
	if errors.Is(err, errNoForm) {
		return p, errNoLink
	}
	return p, err
}

// link is what a private link of an installation opens, while it works.
func (s *store) link(ctx context.Context, installation, token string) (private, error) {
	return scanLink(s.pool.QueryRow(ctx, sql(`SELECT `+linkColumns+` FROM `+linkFrom+` WHERE l.installation_id = $1 AND l.hash = $2 AND `+linkLives), installation, hashOf(token)))
}

// followed is the request of a card, while its link works.
func (s *store) followed(ctx context.Context, installation, card string) (private, error) {
	return scanLink(s.pool.QueryRow(ctx, sql(`SELECT `+linkColumns+` FROM `+linkFrom+` WHERE l.installation_id = $1 AND a.card_id = $2 AND `+linkLives), installation, card))
}

// overDrafts is a draft over a ceiling of a day.
type overDrafts struct{ most int }

func (e overDrafts) Error() string { return "too many drafts in a day" }

// saveDraft keeps typed under token, in place of what was there.
func (s *store) saveDraft(ctx context.Context, f form, token, network string, typed url.Values) error {
	raw, err := json.Marshal(typed)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := oneAtATime(ctx, tx, f.installation); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, sql(`UPDATE {prefix}_links SET typed = $3, version = $4, network = $5, saved_at = now()
			WHERE form_id = $1 AND hash = $2 AND answer_id IS NULL`), f.ID, hashOf(token), raw, f.Version, network)
		if err != nil || tag.RowsAffected() > 0 {
			return err
		}
		var ofForm, ofNetwork int
		if err := tx.QueryRow(ctx, sql(`SELECT count(*), count(*) FILTER (WHERE network = $2) FROM {prefix}_links
			WHERE form_id = $1 AND answer_id IS NULL AND saved_at > now() - interval '1 day'`), f.ID, network).Scan(&ofForm, &ofNetwork); err != nil {
			return err
		}
		if ofNetwork >= maxDraftsNetwork {
			return overDrafts{maxDraftsNetwork}
		}
		if ofForm >= maxDraftsForm {
			return overDrafts{maxDraftsForm}
		}
		_, err = tx.Exec(ctx, sql(`INSERT INTO {prefix}_links (hash, installation_id, form_id, typed, version, network) VALUES ($1, $2, $3, $4, $5, $6)`),
			hashOf(token), f.installation, f.ID, raw, f.Version, network)
		return err
	})
}

// follow gives the answer row its private link.
func follow(ctx context.Context, tx pgx.Tx, f form, row int64, token string) error {
	_, err := tx.Exec(ctx, sql(`INSERT INTO {prefix}_links (hash, installation_id, form_id, answer_id, tell_at) VALUES ($1, $2, $3, $4, now())`), hashOf(token), f.installation, f.ID, row)
	return err
}

func dropDraft(ctx context.Context, tx pgx.Tx, f form, token string) error {
	_, err := tx.Exec(ctx, sql(`DELETE FROM {prefix}_links WHERE form_id = $1 AND hash = $2 AND answer_id IS NULL`), f.ID, hashOf(token))
	return err
}

func (s *store) dropLink(ctx context.Context, p private) error {
	_, err := s.exec(ctx, "end a private link", `DELETE FROM {prefix}_links WHERE id = $1`, p.id)
	return err
}

// moved notes where a request is since at. One that is opened again starts over.
func (s *store) moved(ctx context.Context, p private, state string, at time.Time) error {
	_, err := s.exec(ctx, "note where a request is", `UPDATE {prefix}_links SET state = $2,
		handled_at = CASE $2 WHEN '`+stateReceived+`' THEN NULL WHEN '`+stateHandled+`' THEN COALESCE(handled_at, $3) ELSE handled_at END,
		done_at = CASE $2 WHEN '`+stateDone+`' THEN COALESCE(done_at, $3) END
		WHERE id = $1 AND state <> $2`, p.id, state, at)
	return err
}

// message is one of a request: ours is the team's.
type message struct {
	element string
	ours    bool
	text    string
	at      time.Time
}

func (s *store) messages(ctx context.Context, p private, untold bool) ([]message, error) {
	rows, err := s.pool.Query(ctx, sql(`SELECT element, ours, text, at FROM {prefix}_messages WHERE link_id = $1 AND NOT ($2 AND told) ORDER BY id`), p.id, untold)
	if err != nil {
		return nil, fmt.Errorf("read the messages of a request: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (m message, err error) {
		return m, row.Scan(&m.element, &m.ours, &m.text, &m.at)
	})
}

var errManyMessages = errors.New("the request has as many messages as it may")

// addMessage keeps a message once, or says which limit it is over. One of the
// team is on the card already.
func (s *store) addMessage(ctx context.Context, p private, m message) (at time.Time, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, sql(`SELECT id FROM {prefix}_links WHERE id = $1 FOR UPDATE`), p.id).Scan(new(int64)); errors.Is(err, pgx.ErrNoRows) {
			return errNoLink
		} else if err != nil {
			return err
		}
		err := tx.QueryRow(ctx, sql(`SELECT at FROM {prefix}_messages WHERE link_id = $1 AND element = $2`), p.id, m.element).Scan(&at)
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		var all, day int
		var wait float64
		if err := tx.QueryRow(ctx, sql(`SELECT count(*), count(*) FILTER (WHERE today),
			COALESCE(EXTRACT(EPOCH FROM min(at) FILTER (WHERE today) + interval '1 day' - now()), 0)::float8
			FROM (SELECT at, ours = $2 AND at > now() - interval '1 day' AS today FROM {prefix}_messages WHERE link_id = $1) m`), p.id, m.ours).Scan(&all, &day, &wait); err != nil {
			return err
		}
		if all >= maxMessages {
			return errManyMessages
		}
		if day >= maxMessagesDay {
			return overError{refusedDay, maxMessagesDay, time.Duration(wait * float64(time.Second))}
		}
		if err := tx.QueryRow(ctx, sql(`INSERT INTO {prefix}_messages (link_id, element, ours, text, told) VALUES ($1, $2, $3, $4, $3) RETURNING at`), p.id, m.element, m.ours, m.text).Scan(&at); err != nil {
			return err
		}
		if !m.ours {
			_, err = tx.Exec(ctx, sql(`UPDATE {prefix}_links SET tell_at = now() + make_interval(secs => $2), attempts = 0 WHERE id = $1`), p.id, tellLease.Seconds())
			return err
		}
		return nil
	})
	return at, err
}

// telling is a request with something for its card.
type telling struct {
	private
	attempts int
}

// dueLinks gives some of them to one worker.
func (s *store) dueLinks(ctx context.Context, installations []string, most int) (out []telling, err error) {
	rows, err := s.pool.Query(ctx, sql(`UPDATE {prefix}_links SET attempts = attempts + 1, tell_at = now() + make_interval(secs => $3)
		WHERE id IN (SELECT l.id FROM {prefix}_links l JOIN {prefix}_answers a ON a.id = l.answer_id
			WHERE l.tell_at <= now() AND a.card_id <> '' AND l.installation_id = ANY ($1::uuid[]) ORDER BY l.tell_at LIMIT $2 FOR UPDATE OF l SKIP LOCKED)
		RETURNING id, attempts`), installations, most, deliveryLease.Seconds())
	if err != nil {
		return nil, fmt.Errorf("read the requests to tell: %w", err)
	}
	attempts := map[int64]int{}
	var ids []int64
	var id int64
	var n int
	if _, err = pgx.ForEachRow(rows, []any{&id, &n}, func() error { ids, attempts[id] = append(ids, id), n; return nil }); err != nil || len(ids) == 0 {
		return nil, err
	}
	rows, err = s.pool.Query(ctx, sql(`SELECT `+linkColumns+` FROM `+linkFrom+` WHERE l.id = ANY ($1)`), ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (telling, error) {
		p, err := scanLink(row)
		return telling{p, attempts[p.id]}, err
	})
}

// told says which messages are on the card.
func (s *store) told(ctx context.Context, p private, all []message) error {
	var ids []string
	for _, m := range all {
		ids = append(ids, m.element)
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, sql(`UPDATE {prefix}_messages SET told = true WHERE link_id = $1 AND element = ANY ($2)`), p.id, ids); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, sql(`UPDATE {prefix}_links l SET attempts = 0,
			tell_at = CASE WHEN EXISTS (SELECT 1 FROM {prefix}_messages m WHERE m.link_id = l.id AND NOT m.told) THEN now() END WHERE id = $1`), p.id)
		return err
	})
}

func (s *store) tellLater(ctx context.Context, p private, wait time.Duration) error {
	_, err := s.exec(ctx, "tell a card later", `UPDATE {prefix}_links SET tell_at = now() + make_interval(secs => $2) WHERE id = $1`, p.id, wait.Seconds())
	return err
}

// forgetOldLinks erases those that ended, with what they opened.
func (s *store) forgetOldLinks(ctx context.Context) error {
	if _, err := s.exec(ctx, "forget who saved a draft", `UPDATE {prefix}_links SET network = '' WHERE network <> '' AND saved_at < now() - interval '1 day'`); err != nil {
		return err
	}
	_, err := s.exec(ctx, "forget the old private links", `DELETE FROM {prefix}_links WHERE id IN (SELECT l.id FROM `+linkFrom+` WHERE NOT `+linkLives+`)`)
	return err
}
