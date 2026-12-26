package main

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	officeext "github.com/cto-up/office-ext-go"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// migrations make the service's own tables. What a visitor wrote waits in told
// for its card and its files, and stays in said for as long as the form keeps
// answers; sender and network are hashes, kept for a day.
var migrations = []string{
	`CREATE TABLE {prefix}_forms (
		id text PRIMARY KEY,
		installation_id uuid NOT NULL REFERENCES {prefix}_installations (id) ON DELETE CASCADE,
		team_id text NOT NULL,
		author_id text NOT NULL,
		lang text NOT NULL,
		title text NOT NULL,
		intro text NOT NULL,
		thanks text NOT NULL,
		questions jsonb NOT NULL,
		version integer NOT NULL DEFAULT 1,
		created_at timestamptz NOT NULL DEFAULT now(),
		updated_at timestamptz NOT NULL DEFAULT now()
	);
	CREATE INDEX {prefix}_forms_team ON {prefix}_forms (installation_id, team_id);
	CREATE TABLE {prefix}_answers (
		id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
		installation_id uuid NOT NULL REFERENCES {prefix}_installations (id) ON DELETE CASCADE,
		form_id text NOT NULL REFERENCES {prefix}_forms (id) ON DELETE CASCADE,
		key text NOT NULL,
		ref text NOT NULL,
		test boolean NOT NULL DEFAULT false,
		sender text NOT NULL DEFAULT '',
		network text NOT NULL DEFAULT '',
		told jsonb,
		card_id text NOT NULL DEFAULT '',
		creating boolean NOT NULL DEFAULT false,
		attempts integer NOT NULL DEFAULT 0,
		next_at timestamptz NOT NULL DEFAULT now(),
		sent_at timestamptz NOT NULL DEFAULT now(),
		UNIQUE (form_id, key)
	);
	CREATE INDEX {prefix}_answers_sent ON {prefix}_answers (installation_id, sent_at);
	CREATE INDEX {prefix}_answers_waiting ON {prefix}_answers (next_at) WHERE told IS NOT NULL;
	CREATE TABLE {prefix}_refused (
		installation_id uuid NOT NULL REFERENCES {prefix}_installations (id) ON DELETE CASCADE,
		form_id text NOT NULL REFERENCES {prefix}_forms (id) ON DELETE CASCADE,
		day date NOT NULL DEFAULT current_date,
		reason text NOT NULL,
		n integer NOT NULL DEFAULT 1,
		PRIMARY KEY (form_id, day, reason)
	);`,
	// A question was a field of the board, and nothing else.
	`UPDATE {prefix}_forms SET questions = (SELECT COALESCE(jsonb_agg(jsonb_build_object('id', 'f' || n, 'kind', 'field', 'label', '',
		'field', q->>'key', 'fieldLabel', q->>'label', 'required', q->'required') ORDER BY n), '[]')
		FROM jsonb_array_elements(questions) WITH ORDINALITY AS e(q, n))`,
	// The files somebody sent wait here for their card. Without an answer they
	// are still arriving.
	`CREATE TABLE {prefix}_files (
		id text PRIMARY KEY,
		n bigint GENERATED ALWAYS AS IDENTITY,
		installation_id uuid NOT NULL REFERENCES {prefix}_installations (id) ON DELETE CASCADE,
		form_id text NOT NULL REFERENCES {prefix}_forms (id) ON DELETE CASCADE,
		answer_id bigint REFERENCES {prefix}_answers (id) ON DELETE CASCADE,
		name text NOT NULL DEFAULT '',
		size bigint NOT NULL DEFAULT 0,
		arrived_at timestamptz NOT NULL DEFAULT now()
	);
	CREATE INDEX {prefix}_files_installation ON {prefix}_files (installation_id);
	CREATE INDEX {prefix}_files_answer ON {prefix}_files (answer_id);
	CREATE TABLE {prefix}_file_pieces (
		file_id text NOT NULL REFERENCES {prefix}_files (id) ON DELETE CASCADE,
		n integer NOT NULL,
		data bytea NOT NULL,
		PRIMARY KEY (file_id, n)
	);
	ALTER TABLE {prefix}_file_pieces ALTER COLUMN data SET STORAGE EXTERNAL;`,
	// An answer that came before has nothing in said: it is on its card only.
	`ALTER TABLE {prefix}_forms
		ADD COLUMN destination text NOT NULL DEFAULT 'cards',
		ADD COLUMN closes_at timestamptz,
		ADD COLUMN max_answers integer NOT NULL DEFAULT 0,
		ADD COLUMN keep_for text NOT NULL DEFAULT '1_year',
		ADD COLUMN closing text NOT NULL DEFAULT '',
		ADD COLUMN contact text NOT NULL DEFAULT '';
	ALTER TABLE {prefix}_answers ADD COLUMN said jsonb;
	CREATE INDEX {prefix}_answers_form ON {prefix}_answers (form_id, id);
	CREATE INDEX {prefix}_answers_email ON {prefix}_answers (installation_id, lower(said->>'email')) WHERE said IS NOT NULL;
	CREATE INDEX {prefix}_answers_kept ON {prefix}_answers (sent_at) WHERE said IS NOT NULL;`,
	// A private link opens what somebody typed and did not send, or the answer
	// they sent. tell_at is when its card is to hear of it.
	`ALTER TABLE {prefix}_forms
		ADD COLUMN follow boolean NOT NULL DEFAULT true,
		ADD COLUMN received text NOT NULL DEFAULT '',
		ADD COLUMN handled text NOT NULL DEFAULT '',
		ADD COLUMN done text NOT NULL DEFAULT '';
	CREATE TABLE {prefix}_links (
		id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
		hash text NOT NULL UNIQUE,
		installation_id uuid NOT NULL REFERENCES {prefix}_installations (id) ON DELETE CASCADE,
		form_id text NOT NULL REFERENCES {prefix}_forms (id) ON DELETE CASCADE,
		answer_id bigint REFERENCES {prefix}_answers (id) ON DELETE CASCADE,
		typed jsonb,
		version integer NOT NULL DEFAULT 0,
		network text NOT NULL DEFAULT '',
		saved_at timestamptz NOT NULL DEFAULT now(),
		state text NOT NULL DEFAULT 'received',
		handled_at timestamptz,
		done_at timestamptz,
		tell_at timestamptz,
		attempts integer NOT NULL DEFAULT 0
	);
	CREATE INDEX {prefix}_links_form ON {prefix}_links (form_id, saved_at);
	CREATE INDEX {prefix}_links_answer ON {prefix}_links (answer_id);
	CREATE INDEX {prefix}_links_tell ON {prefix}_links (tell_at) WHERE tell_at IS NOT NULL;
	CREATE INDEX {prefix}_answers_card ON {prefix}_answers (installation_id, card_id) WHERE card_id <> '';
	CREATE TABLE {prefix}_messages (
		id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
		link_id bigint NOT NULL REFERENCES {prefix}_links (id) ON DELETE CASCADE,
		element text NOT NULL,
		ours boolean NOT NULL,
		text text NOT NULL,
		told boolean NOT NULL,
		at timestamptz NOT NULL DEFAULT now(),
		UNIQUE (link_id, element)
	);`,
	// inside is an answer given in Office. One that is not grouped is anonymous
	// and waits for others to be read with.
	`ALTER TABLE {prefix}_forms
		ADD COLUMN audience text NOT NULL DEFAULT 'public',
		ADD COLUMN teams text[] NOT NULL DEFAULT '{}',
		ADD COLUMN anonymous boolean NOT NULL DEFAULT false,
		ADD COLUMN sites text[] NOT NULL DEFAULT '{}';
	ALTER TABLE {prefix}_answers
		ADD COLUMN inside boolean NOT NULL DEFAULT false,
		ADD COLUMN grouped boolean NOT NULL DEFAULT true;
	CREATE TABLE {prefix}_meetings (
		installation_id uuid NOT NULL REFERENCES {prefix}_installations (id) ON DELETE CASCADE,
		meeting_id text NOT NULL,
		form_id text NOT NULL REFERENCES {prefix}_forms (id) ON DELETE CASCADE,
		person_id text NOT NULL,
		shown boolean NOT NULL DEFAULT false,
		added_at timestamptz NOT NULL DEFAULT now(),
		PRIMARY KEY (installation_id, meeting_id)
	);`,
}

const (
	refLength = 10
	// refusedDays is how far back the page Forms counts what was refused.
	refusedDays = 7
	// deliveryLease is when an answer may be taken again: whoever took it died.
	deliveryLease = 2 * time.Minute
)

type store struct {
	pool *pgxpool.Pool
	// filesWaiting is maxFilesWaiting, less in the tests.
	filesWaiting int64
}

func openStore(s officeext.Store) (*store, error) {
	pg, ok := s.(*officeext.PostgresStore)
	if !ok {
		return nil, errors.New("this service needs a database: set DATABASE_URL")
	}
	return &store{pg.Pool(), maxFilesWaiting}, nil
}

func sql(q string) string { return strings.ReplaceAll(q, "{prefix}", "ctoup_forms") }

func (s *store) exec(ctx context.Context, what, q string, args ...any) (pgconn.CommandTag, error) {
	tag, err := s.pool.Exec(ctx, sql(q), args...)
	if err != nil {
		return tag, fmt.Errorf("%s: %w", what, err)
	}
	return tag, nil
}

var (
	errNoForm = errors.New("no such form")
	errFull   = errors.New("the team has as many forms as it may")
)

const formColumns = `f.id, f.installation_id::text, f.team_id, f.author_id, f.lang, f.title, f.intro, f.thanks, f.questions, f.version,
	f.destination, f.closes_at, f.max_answers, f.keep_for, f.closing, f.contact, f.follow, f.received, f.handled, f.done,
	f.audience, f.teams, f.anonymous, f.sites`

func scanForm(row pgx.Row, more ...any) (form, error) {
	var f form
	err := row.Scan(append([]any{&f.ID, &f.installation, &f.team, &f.author, &f.lang, &f.Title, &f.Intro, &f.Thanks, &f.Questions, &f.Version,
		&f.Destination, &f.ClosesAt, &f.MaxAnswers, &f.KeepFor, &f.Closing, &f.Contact, &f.Follow, &f.Received, &f.Handled, &f.Done,
		&f.Audience, &f.Teams, &f.Anonymous, &f.Sites}, more...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return f, errNoForm
	}
	return f, err
}

// public is the form at an address, whoever asks.
func (s *store) public(ctx context.Context, id string) (form, error) {
	return scanForm(s.pool.QueryRow(ctx, sql(`SELECT `+formColumns+` FROM {prefix}_forms f WHERE id = $1`), id))
}

// form is one of a team's.
func (s *store) form(ctx context.Context, installation, team, id string) (form, error) {
	return scanForm(s.pool.QueryRow(ctx, sql(`SELECT `+formColumns+` FROM {prefix}_forms f WHERE installation_id = $1 AND team_id = $2 AND id = $3`), installation, team, id))
}

// save makes empty into a form when id is "", or changes the form id of its
// team. change gets the form as it is now: two people who save at once both do.
// answers are those it has, sent or kept for later.
func (s *store) save(ctx context.Context, empty form, id string, change func(was form, answers int) (form, error)) (f form, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		was, answers := empty, 0
		if id == "" {
			err = s.room(ctx, tx, empty)
		} else {
			was, err = scanForm(tx.QueryRow(ctx, sql(`SELECT `+formColumns+` FROM {prefix}_forms f WHERE installation_id = $1 AND team_id = $2 AND id = $3 FOR UPDATE`), empty.installation, empty.team, id))
			if err == nil {
				err = tx.QueryRow(ctx, sql(`SELECT (SELECT count(*) FROM {prefix}_answers WHERE form_id = $1 AND NOT test)
					+ (SELECT count(*) FROM {prefix}_links WHERE form_id = $1 AND answer_id IS NULL)`), id).Scan(&answers)
			}
		}
		if err != nil {
			return err
		}
		if f, err = change(was, answers); err != nil {
			return err
		}
		questions, err := json.Marshal(append([]question{}, f.Questions...))
		if err != nil {
			return err
		}
		if id == "" {
			f, err = scanForm(tx.QueryRow(ctx, sql(`INSERT INTO {prefix}_forms AS f (id, installation_id, team_id, author_id, lang, title, intro, thanks, questions, destination, closes_at, max_answers, keep_for, closing, contact, follow, received, handled, done, audience, teams, anonymous, sites)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23) RETURNING `+formColumns), rand.Text(), f.installation, f.team, f.author, f.lang, f.Title, f.Intro, f.Thanks, questions,
				f.Destination, f.ClosesAt, f.MaxAnswers, f.KeepFor, f.Closing, f.Contact, f.Follow, f.Received, f.Handled, f.Done, f.Audience, f.Teams, f.Anonymous, f.Sites))
			return err
		}
		f, err = scanForm(tx.QueryRow(ctx, sql(`UPDATE {prefix}_forms f SET title = $2, intro = $3, thanks = $4, questions = $5, version = version + 1, updated_at = now(),
			destination = $6, closes_at = $7, max_answers = $8, keep_for = $9, closing = $10, contact = $11, follow = $12, received = $13, handled = $14, done = $15,
			audience = $16, teams = $17, anonymous = $18, sites = $19
			WHERE id = $1 RETURNING `+formColumns), id, f.Title, f.Intro, f.Thanks, questions, f.Destination, f.ClosesAt, f.MaxAnswers, f.KeepFor, f.Closing, f.Contact, f.Follow, f.Received, f.Handled, f.Done, f.Audience, f.Teams, f.Anonymous, f.Sites))
		return err
	})
	return f, err
}

// room says whether the team may have one more form.
func (s *store) room(ctx context.Context, tx pgx.Tx, f form) error {
	if err := oneAtATime(ctx, tx, f.installation); err != nil {
		return err
	}
	var n int
	if err := tx.QueryRow(ctx, sql(`SELECT count(*) FROM {prefix}_forms WHERE installation_id = $1 AND team_id = $2`), f.installation, f.team).Scan(&n); err != nil {
		return err
	}
	if n >= maxForms {
		return errFull
	}
	return nil
}

// oneAtATime holds the others of an installation until tx ends.
func oneAtATime(ctx context.Context, tx pgx.Tx, installation string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "ctoup_forms "+installation)
	return err
}

// counts are what became of a form's answers.
type counts struct {
	Answers int `json:"answers"`
	// Kept are those whose words this service still has.
	Kept int `json:"kept"`
	// Waiting are those whose card is not made yet.
	Waiting int `json:"waiting"`
	// Files are those whose card is made, and has not all their files.
	Files   int            `json:"files"`
	Refused map[string]int `json:"refused"`
	// Few says that an anonymous form has none to four answers, and not which.
	Few bool `json:"few,omitempty"`
	// Full says that as many came as the form takes.
	Full bool `json:"full,omitempty"`
	// came is all of them, to know whether the form is closed. Of an anonymous
	// form, alone are those that nobody has read yet, and aloneKept those of them
	// that still have their words.
	came, alone, aloneKept int
}

func (c *counts) scan() []any {
	return []any{&c.came, &c.Kept, &c.Waiting, &c.Files, &c.Refused, &c.alone, &c.aloneKept}
}

// of leaves out what the team of an anonymous form is not to see: a number that
// grows by one says who has just answered, so this one grows by five.
func (c counts) of(f form) counts {
	c.Answers, c.Full = c.came, f.MaxAnswers > 0 && c.came >= f.MaxAnswers
	if !f.Anonymous {
		return c
	}
	c.Answers, c.Kept = c.came-c.alone%group, c.Kept-c.aloneKept%group
	if c.Few = c.Kept < group; c.Few {
		c.Answers, c.Kept = 0, 0
	}
	return c
}

const countColumns = `(SELECT count(*) FROM {prefix}_answers a WHERE a.form_id = f.id AND NOT a.test),
	(SELECT count(*) FROM {prefix}_answers a WHERE a.form_id = f.id AND a.said IS NOT NULL),
	(SELECT count(*) FROM {prefix}_answers a WHERE a.form_id = f.id AND a.told IS NOT NULL AND a.card_id = ''),
	(SELECT count(*) FROM {prefix}_answers a WHERE a.form_id = f.id AND a.told IS NOT NULL AND a.card_id <> ''),
	(SELECT COALESCE(jsonb_object_agg(reason, n), '{}') FROM (SELECT reason, sum(n) AS n FROM {prefix}_refused r
		WHERE r.form_id = f.id AND day > current_date - $3::int GROUP BY reason) AS r),
	(SELECT count(*) FROM {prefix}_answers a WHERE a.form_id = f.id AND NOT a.grouped),
	(SELECT count(*) FROM {prefix}_answers a WHERE a.form_id = f.id AND NOT a.grouped AND a.said IS NOT NULL)`

type listed struct {
	form
	counts
}

func (s *store) list(ctx context.Context, installation, team string) ([]listed, error) {
	rows, err := s.pool.Query(ctx, sql(`SELECT `+formColumns+`, `+countColumns+` FROM {prefix}_forms f
		WHERE installation_id = $1 AND team_id = $2 ORDER BY f.updated_at DESC, f.id`), installation, team, refusedDays)
	if err != nil {
		return nil, fmt.Errorf("list the forms: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (l listed, err error) {
		l.form, err = scanForm(row, l.scan()...)
		l.counts = l.of(l.form)
		return l, err
	})
}

func (s *store) counts(ctx context.Context, f form) (c counts, err error) {
	err = s.pool.QueryRow(ctx, sql(`SELECT `+countColumns+` FROM {prefix}_forms f WHERE f.installation_id = $1 AND f.id = $2`), f.installation, f.ID, refusedDays).
		Scan(c.scan()...)
	return c.of(f), err
}

var errWaiting = errors.New("answers wait for their card")

// delete keeps a form whose answers are nowhere else yet.
func (s *store) delete(ctx context.Context, installation, team, id string) error {
	tag, err := s.exec(ctx, "delete a form", `DELETE FROM {prefix}_forms f WHERE installation_id = $1 AND team_id = $2 AND id = $3
		AND NOT EXISTS (SELECT 1 FROM {prefix}_answers a WHERE a.form_id = f.id AND told IS NOT NULL)`, installation, team, id)
	if err != nil || tag.RowsAffected() > 0 {
		return err
	}
	if _, err := s.form(ctx, installation, team, id); err != nil {
		return err
	}
	return errWaiting
}

func (s *store) usage(ctx context.Context, installation string) (forms, answers int64, err error) {
	err = s.pool.QueryRow(ctx, sql(`SELECT (SELECT count(*) FROM {prefix}_forms WHERE installation_id = $1), (SELECT count(*) FROM {prefix}_answers WHERE installation_id = $1 AND grouped)`), installation).Scan(&forms, &answers)
	return forms, answers, err
}

// Why an answer is refused, as the page Forms counts it.
const (
	refusedEmail   = "email"
	refusedNetwork = "network"
	refusedPerson  = "person"
	refusedDay     = "day"
	refusedRobot   = "robot"
	// refusedFile is a file that no card took in time.
	refusedFile = "file"
	// refusedRoom is an answer whose files are over maxFilesWaiting.
	refusedRoom = "room"
	// refusedClosed is an answer that came once the form was closed.
	refusedClosed = "closed"
)

// ceiling is how many answers an organization takes within a time. Those given
// inside Office have their own of a day.
type ceiling struct {
	reason, where string
	most, inside  int
	within        time.Duration
}

const (
	maxFromEmail   = 5
	maxFromNetwork = 60
	maxInADay      = 200
	// maxInsideADay is for the members, whom Office slows down by itself.
	maxInsideADay = 2000
)

var ceilings = []ceiling{
	{refusedEmail, `sender = $2`, maxFromEmail, maxFromEmail, time.Hour},
	{refusedNetwork, `network = $2`, maxFromNetwork, maxFromNetwork, time.Hour},
	{refusedDay, `inside::text = $2`, maxInADay, maxInsideADay, 24 * time.Hour},
}

// overError is an answer over a ceiling, and how long until one fits.
type overError struct {
	reason string
	most   int
	wait   time.Duration
}

func (e overError) Error() string { return "over the ceiling " + e.reason }

// visit is an answer as it arrived. The same key again is the same answer sent twice.
type visit struct {
	key, sender, network string
	answer               answer
	// link is the private one to give, if any, and draft the one it was typed under.
	link, draft string
	inside      bool
}

// errTurned is an answer to a form that became anonymous, or no longer is, since
// it was read.
var errTurned = errors.New("the form says something else about who sees the answers")

// firstRandom is over any id that the database counts, and all of them are
// numbers that JavaScript has.
const firstRandom = 1 << 45

// scattered is the id of an anonymous answer: its place says nothing of when it came.
func scattered() int64 {
	var raw [8]byte
	_, _ = rand.Read(raw[:])
	return firstRandom + int64(binary.BigEndian.Uint64(raw[:])%(1<<53-firstRandom)) //nolint:gosec // under 1<<53
}

// take keeps an answer, or says which ceiling it is over. kept is false for one
// that is here already.
func (s *store) take(ctx context.Context, f form, v visit) (kept bool, err error) {
	said, err := json.Marshal(v.answer)
	if err != nil {
		return false, err
	}
	told := said
	if f.Destination == toAnswers {
		told = nil
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := oneAtATime(ctx, tx, f.installation); err != nil {
			return err
		}
		var before bool
		if err := tx.QueryRow(ctx, sql(`SELECT EXISTS (SELECT 1 FROM {prefix}_answers WHERE form_id = $1 AND key = $2)`), f.ID, v.key).Scan(&before); err != nil || before {
			return err
		}
		// Held until it is kept, so that nobody changes what was promised meanwhile.
		if now, err := scanForm(tx.QueryRow(ctx, sql(`SELECT `+formColumns+` FROM {prefix}_forms f WHERE id = $1 FOR SHARE`), f.ID)); err != nil {
			return err
		} else if now.Anonymous != f.Anonymous {
			return errTurned
		}
		if shut, err := isClosed(ctx, tx, f.ID); err != nil {
			return err
		} else if shut {
			return errClosed
		}
		for _, c := range ceilings {
			who := map[string]string{refusedEmail: v.sender, refusedNetwork: v.network, refusedDay: strconv.FormatBool(v.inside)}[c.reason]
			if who == "" {
				continue
			}
			most := c.most
			if v.inside {
				most = c.inside
			}
			var wait float64
			err := tx.QueryRow(ctx, sql(`SELECT EXTRACT(EPOCH FROM sent_at + make_interval(secs => $4) - now())::float8 FROM {prefix}_answers
				WHERE installation_id = $1 AND NOT test AND `+c.where+` AND sent_at > now() - make_interval(secs => $4)
				ORDER BY sent_at DESC OFFSET $3 LIMIT 1`), f.installation, who, most-1, c.within.Seconds()).Scan(&wait)
			if err == nil {
				return overError{c.reason, most, time.Duration(wait * float64(time.Second))}
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("count the answers: %w", err)
			}
		}
		var row int64
		if f.Anonymous {
			err = keepAlone(ctx, tx, f, v, said)
		} else {
			err = tx.QueryRow(ctx, sql(`INSERT INTO {prefix}_answers (installation_id, form_id, key, ref, sender, network, told, said, inside) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`),
				f.installation, f.ID, v.key, newRef(), v.sender, v.network, told, said, v.inside).Scan(&row)
		}
		if err != nil {
			return fmt.Errorf("keep an answer: %w", err)
		}
		kept = true
		if v.link != "" {
			if err := follow(ctx, tx, f, row, v.link); err != nil {
				return fmt.Errorf("give a private link: %w", err)
			}
		}
		if err := dropDraft(ctx, tx, f, v.draft); err != nil {
			return fmt.Errorf("erase a draft: %w", err)
		}
		return ownFiles(ctx, tx, row, v.answer.files)
	})
	return kept && err == nil, err
}

// keepAlone keeps an anonymous answer with its day only.
func keepAlone(ctx context.Context, tx pgx.Tx, f form, v visit, said []byte) error {
	_, err := tx.Exec(ctx, sql(`INSERT INTO {prefix}_answers (id, installation_id, form_id, key, ref, said, inside, grouped, sent_at, next_at)
		OVERRIDING SYSTEM VALUE VALUES ($1, $2, $3, $4, '', $5, $6, false, date_trunc('day', now()), date_trunc('day', now()))`),
		scattered(), f.installation, f.ID, v.key, said, v.inside)
	return err
}

// readTogether lets the anonymous answers that nobody has read be, once they are
// five: what is new since the last reading is then never that of one person.
func (s *store) readTogether(ctx context.Context, f form) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := oneAtATime(ctx, tx, f.installation); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, sql(`UPDATE {prefix}_answers SET grouped = true WHERE form_id = $1 AND NOT grouped
			AND (SELECT count(*) FROM {prefix}_answers WHERE form_id = $1 AND NOT grouped AND said IS NOT NULL) >= $2`), f.ID, group)
		return err
	})
}

func ownFiles(ctx context.Context, tx pgx.Tx, row int64, files []string) error {
	_, err := tx.Exec(ctx, sql(`UPDATE {prefix}_files SET answer_id = $1 WHERE id = ANY ($2)`), row, files)
	return err
}

// newRef finds a card again after an answer of Office was lost.
func newRef() string { return rand.Text()[:refLength] }

func (s *store) refuse(ctx context.Context, f form, reason string) error {
	_, err := s.exec(ctx, "count a refusal", `INSERT INTO {prefix}_refused AS r (installation_id, form_id, reason) VALUES ($1, $2, $3)
		ON CONFLICT (form_id, day, reason) DO UPDATE SET n = r.n + 1`, f.installation, f.ID, reason)
	return err
}

// waiting is an answer whose card is to make.
type waiting struct {
	form
	answer   answer
	row      int64
	ref      string
	attempts int
	// asked says that a card was asked for and that no answer came back.
	asked bool
}

// due gives some answers to one worker.
func (s *store) due(ctx context.Context, installations []string, most int) ([]waiting, error) {
	rows, err := s.pool.Query(ctx, sql(`UPDATE {prefix}_answers a SET attempts = attempts + 1, next_at = now() + make_interval(secs => $3)
		FROM {prefix}_forms f WHERE f.id = a.form_id AND a.id IN (SELECT id FROM {prefix}_answers
			WHERE told IS NOT NULL AND card_id = '' AND next_at <= now() AND installation_id = ANY ($1::uuid[]) ORDER BY next_at LIMIT $2 FOR UPDATE SKIP LOCKED)
		RETURNING `+formColumns+`, a.id, a.ref, a.attempts, a.creating, a.told`), installations, most, deliveryLease.Seconds())
	if err != nil {
		return nil, fmt.Errorf("read the answers that wait: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (w waiting, err error) {
		w.form, err = scanForm(row, &w.row, &w.ref, &w.attempts, &w.asked, &w.answer)
		return w, err
	})
}

func (s *store) asking(ctx context.Context, w waiting) error {
	_, err := s.exec(ctx, "note that a card is asked for", `UPDATE {prefix}_answers SET creating = true WHERE id = $1`, w.row)
	return err
}

// made ends the wait of an answer: it is on the card. If it has files, told
// stays until the card has them.
func (s *store) made(ctx context.Context, w waiting, card string) error {
	_, err := s.exec(ctx, "keep the card", `UPDATE {prefix}_answers SET card_id = $2, creating = false, attempts = 0, next_at = now(),
		told = CASE WHEN EXISTS (SELECT 1 FROM {prefix}_files WHERE answer_id = $1) THEN told END WHERE id = $1`, w.row, card)
	return err
}

func (s *store) later(ctx context.Context, w waiting, wait time.Duration, asked bool) error {
	_, err := s.exec(ctx, "try a card later", `UPDATE {prefix}_answers SET next_at = now() + make_interval(secs => $2), creating = $3 WHERE id = $1`, w.row, wait.Seconds(), asked)
	return err
}

func (s *store) addTest(ctx context.Context, f form, ref, card string, files []string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var row int64
		if err := tx.QueryRow(ctx, sql(`INSERT INTO {prefix}_answers (installation_id, form_id, key, ref, test, card_id, told)
			VALUES ($1, $2, $3, $3, true, $4, CASE WHEN $5 THEN '{}'::jsonb END) RETURNING id`), f.installation, f.ID, ref, card, len(files) > 0).Scan(&row); err != nil {
			return fmt.Errorf("keep a test: %w", err)
		}
		return ownFiles(ctx, tx, row, files)
	})
}

// isTest says whether trying a form of the team made the card.
func (s *store) isTest(ctx context.Context, installation, team, card string) (yes bool, err error) {
	err = s.pool.QueryRow(ctx, sql(`SELECT EXISTS (SELECT 1 FROM {prefix}_answers a JOIN {prefix}_forms f ON f.id = a.form_id
		WHERE a.installation_id = $1 AND f.team_id = $2 AND a.card_id = $3 AND a.test)`), installation, team, card).Scan(&yes)
	return yes, err
}

func (s *store) forgetTest(ctx context.Context, installation, card string) error {
	_, err := s.exec(ctx, "forget a test", `DELETE FROM {prefix}_answers WHERE installation_id = $1 AND card_id = $2 AND test`, installation, card)
	return err
}

// forgetSenders ends the day for which the ceilings need to know who sent.
func (s *store) forgetSenders(ctx context.Context) error {
	_, err := s.exec(ctx, "forget the senders", `UPDATE {prefix}_answers SET sender = '', network = '' WHERE sender <> '' AND sent_at < now() - interval '1 day'`)
	return err
}
