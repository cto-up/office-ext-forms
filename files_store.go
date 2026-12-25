package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/jackc/pgx/v5"
)

func (s *store) addFile(ctx context.Context, f form) (id string, err error) {
	id = rand.Text()
	_, err = s.exec(ctx, "begin a file", `INSERT INTO {prefix}_files (id, installation_id, form_id) VALUES ($1, $2, $3)`, id, f.installation, f.ID)
	return id, err
}

// addPiece says errNoRoom when the organization has too much that waits.
func (s *store) addPiece(ctx context.Context, f form, id string, n int, data []byte) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := oneAtATime(ctx, tx, f.installation); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, sql(`UPDATE {prefix}_files SET size = size + $3 WHERE id = $1
			AND (SELECT COALESCE(sum(size), 0) FROM {prefix}_files WHERE installation_id = $2) + $3 <= $4`), id, f.installation, len(data), s.filesWaiting)
		if err != nil {
			return fmt.Errorf("make room for a file: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return errNoRoom
		}
		_, err = tx.Exec(ctx, sql(`INSERT INTO {prefix}_file_pieces (file_id, n, data) VALUES ($1, $2, $3)`), id, n, data)
		return err
	})
}

func (s *store) nameFile(ctx context.Context, id, name string) error {
	_, err := s.exec(ctx, "name a file", `UPDATE {prefix}_files SET name = $2 WHERE id = $1`, id, name)
	return err
}

func (s *store) dropFiles(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := s.exec(ctx, "erase files", `DELETE FROM {prefix}_files WHERE id = ANY ($1)`, ids)
	return err
}

func (s *store) piece(ctx context.Context, id string, n int) (data []byte, err error) {
	err = s.pool.QueryRow(ctx, sql(`SELECT data FROM {prefix}_file_pieces WHERE file_id = $1 AND n = $2`), id, n).Scan(&data)
	return data, err
}

// file is all of one, in memory.
func (s *store) file(ctx context.Context, id string) ([]byte, error) {
	var size int
	if err := s.pool.QueryRow(ctx, sql(`SELECT size FROM {prefix}_files WHERE id = $1`), id).Scan(&size); err != nil {
		return nil, fmt.Errorf("read a file: %w", err)
	}
	out := make([]byte, 0, size)
	for n := 0; len(out) < size; n++ {
		piece, err := s.piece(ctx, id, n)
		if err != nil {
			return nil, fmt.Errorf("read a file: %w", err)
		}
		out = append(out, piece...)
	}
	return out, nil
}

// pieces reads a kept file anywhere, a piece in memory at a time.
type pieces struct {
	ctx  context.Context
	db   *store
	id   string
	at   int
	held []byte
}

func (p *pieces) ReadAt(out []byte, off int64) (read int, err error) {
	for read < len(out) {
		n, from := int(off/pieceSize), int(off%pieceSize)
		if n != p.at {
			if p.held, err = p.db.piece(p.ctx, p.id, n); errors.Is(err, pgx.ErrNoRows) {
				p.at = -1
				return read, io.EOF
			} else if err != nil {
				return read, err
			}
			p.at = n
		}
		if from >= len(p.held) {
			return read, io.EOF
		}
		got := copy(out[read:], p.held[from:])
		read, off = read+got, off+int64(got)
	}
	return read, nil
}

// giving is an answer whose card is made and whose files are not on it yet.
type giving struct {
	installation, team, card string
	row                      int64
	attempts                 int
	files                    []sentFile
}

func (s *store) dueFiles(ctx context.Context, installations []string) (g giving, err error) {
	err = s.pool.QueryRow(ctx, sql(`UPDATE {prefix}_answers a SET attempts = attempts + 1, next_at = now() + make_interval(secs => $2)
		FROM {prefix}_forms f WHERE f.id = a.form_id AND a.id = (SELECT id FROM {prefix}_answers
			WHERE told IS NOT NULL AND card_id <> '' AND next_at <= now() AND installation_id = ANY ($1::uuid[]) ORDER BY next_at LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING a.installation_id::text, f.team_id, a.card_id, a.id, a.attempts`), installations, fileLease.Seconds()).
		Scan(&g.installation, &g.team, &g.card, &g.row, &g.attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return g, nil
	}
	if err != nil {
		return g, fmt.Errorf("read the files that wait: %w", err)
	}
	rows, err := s.pool.Query(ctx, sql(`SELECT id, name, size FROM {prefix}_files WHERE answer_id = $1 ORDER BY n`), g.row)
	if err != nil {
		return g, fmt.Errorf("read the files of an answer: %w", err)
	}
	g.files, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (f sentFile, err error) {
		return f, row.Scan(&f.ID, &f.Name, &f.Size)
	})
	return g, err
}

func (s *store) filesGiven(ctx context.Context, row int64) error {
	_, err := s.exec(ctx, "end the files of an answer", `WITH gone AS (DELETE FROM {prefix}_files WHERE answer_id = $1)
		UPDATE {prefix}_answers SET told = NULL WHERE id = $1`, row)
	return err
}

func (s *store) filesLater(ctx context.Context, row int64, wait time.Duration) error {
	_, err := s.exec(ctx, "try the files later", `UPDATE {prefix}_answers SET next_at = now() + make_interval(secs => $2) WHERE id = $1`, row, wait.Seconds())
	return err
}

// forgetOldFiles erases those of a visitor who left, and those that no card
// took in time, which the page Forms counts.
func (s *store) forgetOldFiles(ctx context.Context) error {
	if _, err := s.exec(ctx, "erase the files nobody sent", `DELETE FROM {prefix}_files WHERE answer_id IS NULL AND arrived_at < now() - interval '1 hour'`); err != nil {
		return err
	}
	_, err := s.exec(ctx, "erase the files that waited too long", `WITH late AS (
			DELETE FROM {prefix}_files WHERE arrived_at < now() - make_interval(secs => $1) RETURNING installation_id, form_id, answer_id
		), done AS (
			UPDATE {prefix}_answers SET told = NULL WHERE card_id <> '' AND id IN (SELECT answer_id FROM late)
		)
		INSERT INTO {prefix}_refused AS r (installation_id, form_id, reason, n) SELECT installation_id, form_id, $2, count(*) FROM late GROUP BY 1, 2
		ON CONFLICT (form_id, day, reason) DO UPDATE SET n = r.n + EXCLUDED.n`, fileLast.Seconds(), refusedFile)
	return err
}
