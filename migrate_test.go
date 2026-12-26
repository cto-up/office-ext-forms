package main

import (
	"context"
	"net/url"
	"reflect"
	"testing"

	officeext "github.com/cto-up/office-ext-go"
)

// A service that already has forms and answers goes on with them, whichever
// version it is: 2 is the one before files, 3 the one before kept answers, 4 the
// one before private links, 5 the one before audiences.
func TestADatabaseOfAVersionBefore(t *testing.T) {
	for _, version := range []int{2, 3, 4, 5} {
		t.Run(itoa(version), func(t *testing.T) { goesOnFrom(t, version) })
	}
}

func goesOnFrom(t *testing.T, version int) {
	all := migrations
	migrations = all[:version]
	t.Cleanup(func() { migrations = all })
	r := newRig(t)
	r.exec(`INSERT INTO {prefix}_forms (id, installation_id, team_id, author_id, lang, title, intro, thanks, questions)
		VALUES ('OLD', $1, $2, 'ana', 'en', 'An old form', '', '', '[{"id":"what","kind":"short","label":"What?","required":true}]')`, r.in.ID, team)
	r.exec(`INSERT INTO {prefix}_answers (installation_id, form_id, key, ref, card_id, sent_at) VALUES ($1, 'OLD', 'a', 'REFA', 'card-1', now() - interval '3 days')`, r.in.ID)
	r.exec(`INSERT INTO {prefix}_answers (installation_id, form_id, key, ref, told) VALUES ($1, 'OLD', 'b', 'REFB', '{"email":"lea@example.com","values":[{"label":"What?","kind":"short","shown":"It waited"}]}')`, r.in.ID)
	r.exec(`INSERT INTO {prefix}_answers (installation_id, form_id, key, ref, test, card_id) VALUES ($1, 'OLD', 'c', 'c', true, 'card-2')`, r.in.ID)

	migrations = all
	pg, err := officeext.OpenPostgres(context.Background(), officeext.PostgresConfig{URL: r.pg.Pool().Config().ConnString(), Key: testKey, Manifest: manifest, Migrations: migrations})
	must(t, err)
	pg.Close()

	r.deliver()
	if cards := r.office.Cards(); len(cards) != 1 {
		t.Fatalf("%d cards", len(cards))
	}
	has(t, "the card of an answer that waited", r.office.Cards()[0].Description(), "It waited")
	if got := r.send("OLD", url.Values{"q-what": {"A new one"}, inputEmail: {lea}}); got.Code != 303 {
		t.Error(got.Code, got.body)
	}
	r.deliver()
	if n := r.count(`SELECT count(*) FROM {prefix}_links WHERE tell_at IS NULL`); n != 1 {
		t.Errorf("%d private links: the new answer has one, and those before none", n)
	}
	open := dataOf[openForm](t, r.run("ctoup_forms_open", map[string]any{"id": "OLD"}))
	if open.Counts.Answers != 3 || open.Counts.Waiting != 0 || open.Counts.Files != 0 || open.Form.Title != "An old form" || len(open.Form.Questions) != 1 {
		t.Errorf("%+v", open)
	}
	// What came before is on its card only; it counts, and the form says so.
	if open.Counts.Kept != 1 || !reflect.DeepEqual(open.Form.settings, usual) {
		t.Errorf("%+v", open)
	}
	read := dataOf[summed](t, r.run("ctoup_forms_answers", map[string]any{"id": "OLD", "view": viewSummary}))
	if read.Counts.Answers != 3 || read.Summed != 1 || read.Questions[0].Quoted.Texts[0] != "A new one" {
		t.Errorf("%+v", read)
	}
}
