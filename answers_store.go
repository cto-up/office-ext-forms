package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

var errClosed = errors.New("the form is closed")

type querier interface {
	QueryRow(ctx context.Context, q string, args ...any) pgx.Row
}

// isClosed counts every answer that ever came: erasing some opens no form again.
func isClosed(ctx context.Context, db querier, id string) (bool, error) {
	f, err := scanForm(db.QueryRow(ctx, sql(`SELECT `+formColumns+` FROM {prefix}_forms f WHERE id = $1`), id))
	if err != nil {
		return false, err
	}
	n := 0
	if f.MaxAnswers > 0 {
		err = db.QueryRow(ctx, sql(`SELECT count(*) FROM {prefix}_answers WHERE form_id = $1 AND NOT test`), id).Scan(&n)
	}
	return f.closed(n, time.Now()), err
}

// said is an answer that is kept.
type said struct {
	id          int64
	at          time.Time
	card        string
	form, title string
	answer      answer
}

// which are the answers to read, newest first. An empty form or email is any.
type which struct {
	installation, team, form, email string
	// before is the last one read, 0 at first.
	before int64
	most   int
	// none leaves out all of them: too few people answered an anonymous form.
	none bool
}

const saidWhere = `a.said IS NOT NULL AND a.installation_id = $1 AND f.team_id = $2 AND ($3 = '' OR a.form_id = $3)
	AND ($4 = '' OR lower(a.said->>'email') = lower($4))`

// said gives each answer to one, until it returns false.
func (s *store) said(ctx context.Context, w which, one func(said) bool) error {
	if w.none {
		return nil
	}
	rows, err := s.pool.Query(ctx, sql(`SELECT a.id, a.sent_at, a.card_id, f.id, f.title, a.said FROM {prefix}_answers a JOIN {prefix}_forms f ON f.id = a.form_id
		WHERE `+saidWhere+` AND ($5::bigint = 0 OR a.id < $5) AND a.grouped ORDER BY a.id DESC LIMIT $6`), w.installation, w.team, w.form, w.email, w.before, w.most)
	if err != nil {
		return fmt.Errorf("read the answers: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var x said
		if err := rows.Scan(&x.id, &x.at, &x.card, &x.form, &x.title, &x.answer); err != nil {
			return fmt.Errorf("read an answer: %w", err)
		}
		if !one(x) {
			return nil
		}
	}
	return rows.Err()
}

// saidBy counts the answers of an address.
func (s *store) saidBy(ctx context.Context, w which) (n int, err error) {
	err = s.pool.QueryRow(ctx, sql(`SELECT count(*) FROM {prefix}_answers a JOIN {prefix}_forms f ON f.id = a.form_id WHERE `+saidWhere),
		w.installation, w.team, w.form, w.email).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count the answers of a person: %w", err)
	}
	return n, nil
}

// erase forgets what one person wrote in the forms of a team, and gives the
// cards that still have it. That an answer came stays, for the count.
func (s *store) erase(ctx context.Context, w which) (n int, cards []string, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, sql(`UPDATE {prefix}_answers a SET said = NULL, told = NULL, sender = '' FROM {prefix}_forms f
			WHERE f.id = a.form_id AND `+saidWhere+` RETURNING a.id, a.card_id`), w.installation, w.team, w.form, w.email)
		if err != nil {
			return err
		}
		var ids []int64
		var id int64
		var card string
		if _, err = pgx.ForEachRow(rows, []any{&id, &card}, func() error {
			if ids = append(ids, id); card != "" {
				cards = append(cards, card)
			}
			return nil
		}); err != nil {
			return err
		}
		n = len(ids)
		if _, err = tx.Exec(ctx, sql(`DELETE FROM {prefix}_files WHERE answer_id = ANY ($1)`), ids); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, sql(`DELETE FROM {prefix}_links l USING {prefix}_forms f WHERE f.id = l.form_id AND l.installation_id = $1 AND f.team_id = $2 AND ($3 = '' OR f.id = $3)
			AND (l.answer_id = ANY ($5) OR EXISTS (SELECT 1 FROM jsonb_each(l.typed) t, jsonb_array_elements_text(t.value) one WHERE lower(one) = lower($4)))`),
			w.installation, w.team, w.form, w.email, ids)
		return err
	})
	if err != nil {
		return 0, nil, fmt.Errorf("erase the answers of a person: %w", err)
	}
	return n, cards, nil
}

// forgetOldAnswers erases what is past the time its form keeps it. One that
// still waits for its card goes once it has it.
func (s *store) forgetOldAnswers(ctx context.Context) error {
	_, err := s.exec(ctx, "forget the old answers", `UPDATE {prefix}_answers a SET said = NULL FROM {prefix}_forms f
		WHERE f.id = a.form_id AND a.said IS NOT NULL AND a.told IS NULL
		AND a.sent_at < now() - CASE f.keep_for WHEN $1 THEN interval '30 days' WHEN $2 THEN interval '1 year' END`, keepMonth, keepYear)
	return err
}
