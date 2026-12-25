package main

import (
	"context"
	"net/url"
	"testing"

	officeext "github.com/cto-up/office-ext-go"
)

// firstVersion is how many migrations the version before files had.
const firstVersion = 2

// A service that already has forms and answers goes on with them.
func TestADatabaseOfTheVersionBefore(t *testing.T) {
	all := migrations
	migrations = all[:firstVersion]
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
	open := dataOf[openForm](t, r.run("ctoup_forms_open", map[string]any{"id": "OLD"}))
	if open.Counts.Answers != 3 || open.Counts.Waiting != 0 || open.Counts.Files != 0 || open.Form.Title != "An old form" || len(open.Form.Questions) != 1 {
		t.Errorf("%+v", open)
	}
}
