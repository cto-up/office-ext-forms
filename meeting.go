package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	officeext "github.com/cto-up/office-ext-go"
	"github.com/jackc/pgx/v5"
)

// A meeting has one form at a time. The panel's own state is written by anybody
// there, so it says at most that something changed: which form it is, and
// whether its results show, is asked here each time.

const meetingDays = 30

// put is a form that somebody put in a meeting.
type put struct {
	form   string
	person string
	shown  bool
}

func (s *store) inMeeting(ctx context.Context, installation, meeting string) (p put, err error) {
	err = s.pool.QueryRow(ctx, sql(`SELECT form_id, person_id, shown FROM {prefix}_meetings WHERE installation_id = $1 AND meeting_id = $2`),
		installation, meeting).Scan(&p.form, &p.person, &p.shown)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, errNoForm
	}
	return p, err
}

func (s *store) putInMeeting(ctx context.Context, installation, meeting string, p put) error {
	_, err := s.exec(ctx, "put a form in a meeting", `INSERT INTO {prefix}_meetings (installation_id, meeting_id, form_id, person_id) VALUES ($1, $2, $3, $4)
		ON CONFLICT (installation_id, meeting_id) DO UPDATE SET form_id = $3, person_id = $4, shown = false, added_at = now()`,
		installation, meeting, p.form, p.person)
	return err
}

func (s *store) showInMeeting(ctx context.Context, installation, meeting string, p put, on bool) (bool, error) {
	tag, err := s.exec(ctx, "show the results in a meeting", `UPDATE {prefix}_meetings SET shown = $5
		WHERE installation_id = $1 AND meeting_id = $2 AND form_id = $3 AND person_id = $4`, installation, meeting, p.form, p.person, on)
	return tag.RowsAffected() > 0, err
}

func (s *store) endInMeeting(ctx context.Context, installation, meeting, form string) error {
	_, err := s.exec(ctx, "take a form out of a meeting", `DELETE FROM {prefix}_meetings WHERE installation_id = $1 AND meeting_id = $2 AND form_id = $3`, installation, meeting, form)
	return err
}

func (s *store) forgetOldMeetings(ctx context.Context) error {
	_, err := s.exec(ctx, "forget the old meetings", `DELETE FROM {prefix}_meetings WHERE added_at < now() - make_interval(days => $1)`, meetingDays)
	return err
}

func (f form) asksFiles() bool {
	return slices.ContainsFunc(f.Questions, func(q question) bool { return q.Kind == askFile })
}

// inMeeting says why who runs a command in a meeting does not answer f there.
func (f form) inMeeting(run officeext.Run) error {
	guest := run.By.Kind == officeext.WriterGuest
	switch {
	case f.asksFiles():
		return problem("", "This form asks for files, which a meeting does not take. Answer it at its link.",
			"Ce formulaire demande des fichiers, ce qu'une réunion ne prend pas. Répondez-y par son lien.")
	case f.Audience == toPublic, !guest && f.answeredBy(run.TeamID):
		return nil
	case f.Audience == toMembers:
		return problem("", "Only members of the organization answer this form.", "Seuls les membres de l'organisation répondent à ce formulaire.")
	}
	return problem("", "Only some teams answer this form, and you are not in one of them here.", "Seules certaines équipes répondent à ce formulaire, et vous n'êtes dans aucune d'elles ici.")
}

const (
	putIn   = "add"
	showAll = "show"
	hideAll = "hide"
	takeOut = "end"
)

// meeting puts a form in the meeting whose panel is open, or says when its
// results show. Only who put it there says so.
func (s *service) meeting(ctx context.Context, in officeext.Installation, run officeext.Run) (string, error) {
	var input struct{ ID, Do string }
	if err := json.Unmarshal(run.Input, &input); err != nil {
		return "", err
	}
	if run.MeetingID == "" || run.By.Kind != officeext.WriterPerson {
		return "", problem("", "This works in a meeting only.", "Cela ne marche que dans une réunion.")
	}
	mine := put{form: input.ID, person: run.By.ID}
	switch input.Do {
	case putIn:
		f, err := s.db.form(ctx, in.ID, run.TeamID, input.ID)
		if err != nil {
			return "", explained(err)
		}
		if f.asksFiles() {
			return "", f.inMeeting(run)
		}
		if err := s.db.putInMeeting(ctx, in.ID, run.MeetingID, mine); err != nil {
			return "", err
		}
	case showAll, hideAll:
		if ok, err := s.db.showInMeeting(ctx, in.ID, run.MeetingID, mine, input.Do == showAll); err != nil {
			return "", err
		} else if !ok {
			return "", problem("", "Only who put this form in the meeting shows its results.", "Seule la personne qui a mis ce formulaire dans la réunion en montre les résultats.")
		}
	case takeOut:
		at, err := s.db.inMeeting(ctx, in.ID, run.MeetingID)
		if err == nil && at.person != run.By.ID {
			_, err = s.db.form(ctx, in.ID, run.TeamID, input.ID)
		}
		if err != nil {
			return "", explained(err)
		}
		if err := s.db.endInMeeting(ctx, in.ID, run.MeetingID, input.ID); err != nil {
			return "", err
		}
	default:
		return "", errNotOurs
	}
	return s.panel(ctx, in, run)
}

// inPanel is what the panel of a meeting shows to one person.
type inPanel struct {
	Form *formRef `json:"form,omitempty"`
	Page string   `json:"page,omitempty"`
	// Why says that this person does not answer the form.
	Why string `json:"why,omitempty"`
	// Mine is said to who put it there, with how many answers came.
	Mine bool `json:"mine,omitempty"`
	// Anonymous forms show their results by groups.
	Anonymous bool    `json:"anonymous,omitempty"`
	Counts    *counts `json:"counts,omitempty"`
	Shown     bool    `json:"shown,omitempty"`
	// Results are there once they show.
	Results *summed `json:"results,omitempty"`
	// Team says that this person may put in a form of the meeting's team: one
	// of Forms.
	Team  bool       `json:"team,omitempty"`
	Forms []toAnswer `json:"forms"`
}

func (s *service) panel(ctx context.Context, in officeext.Installation, run officeext.Run) (string, error) {
	out := inPanel{Team: run.TeamID != "", Forms: []toAnswer{}}
	at, err := s.db.inMeeting(ctx, in.ID, run.MeetingID)
	if errors.Is(err, errNoForm) {
		if out.Team {
			forms, err := s.db.list(ctx, in.ID, run.TeamID)
			if err != nil {
				return "", err
			}
			for _, f := range forms {
				if !f.asksFiles() && f.Title != "" {
					out.Forms = append(out.Forms, toAnswer{f.ID, f.Title})
				}
			}
		}
		return saidDone.In(run.Locale), run.SetData(out)
	}
	if err != nil {
		return "", err
	}
	f, err := s.db.public(ctx, at.form)
	if err != nil {
		return "", explained(err)
	}
	out.Form, out.Shown = &formRef{f.ID, f.titled()}, at.shown
	out.Anonymous = f.Anonymous
	if out.Mine = at.person == run.By.ID && run.By.Kind == officeext.WriterPerson; out.Mine {
		c, err := s.db.counts(ctx, f)
		if err != nil {
			return "", err
		}
		out.Counts = &c
	}
	var why officeext.Problem
	o, err := s.inside(ctx, in, run, f.ID)
	if errors.As(err, &why) {
		out.Why = why.Message.In(run.Locale)
	} else if err != nil {
		return "", err
	} else if out.Page, err = s.pageInside(ctx, o, run); err != nil {
		return "", err
	}
	if out.Shown {
		if out.Results, err = s.sum(ctx, f, which{installation: in.ID, team: f.team, form: f.ID}); err != nil {
			return "", err
		}
		// Addresses and numbers of people are for the team.
		out.Results.Questions = slices.DeleteFunc(out.Results.Questions, func(b block) bool { return slices.Contains([]string{askEmail, askPhone, askFile}, b.As) })
	}
	return saidDone.In(run.Locale), give(run, summaries, func(z size) any {
		if out.Results == nil {
			return out
		}
		at, some := out, out.Results.at(z)
		at.Results = &some
		return at
	})
}

// pageInside is the form to answer, or that it is closed.
func (s *service) pageInside(ctx context.Context, o opened, run officeext.Run) (string, error) {
	shut, err := isClosed(ctx, s.db.pool, o.ID)
	if err != nil {
		return "", err
	}
	page := o.closedPage()
	if !shut {
		page = s.toFill(o, run).view()
	}
	html, err := draw("body", page)
	if err != nil {
		return "", fmt.Errorf("draw a form inside Office: %w", err)
	}
	return html, nil
}
