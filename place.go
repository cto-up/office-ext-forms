package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"

	officeext "github.com/cto-up/office-ext-go"
)

const (
	brandLimit = loadLimit / 3
	maxLogo    = 512 << 10
	maxOrgName = 200
)

type choice struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// field is one of a board's.
type field struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Kind     string   `json:"kind"`
	Choices  []choice `json:"choices"`
	ReadOnly bool     `json:"readOnly"`
}

const (
	kindText        = "text"
	kindNumber      = "number"
	kindDate        = "date"
	kindChoice      = "choice"
	kindMultiChoice = "multi_choice"
	kindCheckbox    = "checkbox"
	kindEmail       = "email"
)

// askable are the kinds a stranger can answer: people and pages are inside
// Office, where they see nothing.
var askable = []string{kindText, kindNumber, kindDate, kindChoice, kindMultiChoice, kindCheckbox}

func fieldByKey(fields []field, key string) (field, bool) {
	i := slices.IndexFunc(fields, func(f field) bool { return f.Key == key })
	if i < 0 {
		return field{}, false
	}
	return fields[i], true
}

// place is a team's board, as a form finds it.
type place struct {
	// open is false once the extension is off, removed, or no longer in the team.
	open   bool
	in     officeext.Installation
	fields []field
}

// shut are Office's refusals that say that the extension has no work there.
var shut = []string{"key_refused", "extension_not_allowed", "action_not_allowed", "not_team_member", "not_found", "forbidden"}

func codeOf(err error) string {
	var e *officeext.OfficeError
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func fieldsOf(ctx context.Context, in officeext.Installation, team string) ([]field, error) {
	var board struct {
		Fields []field `json:"fields"`
	}
	if err := in.Office.Call(ctx, "office_list_board_columns", map[string]string{"board": team}, &board); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(board.Fields, func(f field) bool {
		return f.ReadOnly || f.Key == fieldFrom || !slices.Contains(askable, f.Kind)
	}), nil
}

var errNotReady = errors.New("the service is starting")

func (s *service) placeOf(ctx context.Context, installation, team string) (place, error) {
	return s.places.get(ctx, installation, team, func(ctx context.Context) (place, error) {
		all := s.all.Load()
		if all == nil {
			return place{}, errNotReady
		}
		list, err := all.List(ctx)
		if err != nil {
			return place{}, err
		}
		i := slices.IndexFunc(list, func(in officeext.Installation) bool { return in.ID == installation })
		if i < 0 {
			return place{}, nil
		}
		p := place{in: list[i]}
		var who struct {
			Extension struct {
				State string `json:"state"`
			} `json:"extension"`
		}
		if err = p.in.Office.Call(ctx, "office_whoami", nil, &who); err == nil && who.Extension.State != "on" {
			return p, nil
		}
		if err == nil {
			p.fields, err = fieldsOf(ctx, p.in, team)
		}
		if slices.Contains(shut, codeOf(err)) {
			return p, nil
		}
		p.open = err == nil
		return p, err
	})
}

// brand is how an organization shows itself to who is not signed in.
type brand struct {
	Name     string
	Logo     []byte
	LogoType string
}

// brandOf never fails: a page without a logo is better than none.
func (s *service) brandOf(ctx context.Context, in officeext.Installation) brand {
	b, err := s.brands.get(ctx, in.ID, "", func(ctx context.Context) (brand, error) {
		raw, err := s.fetch(ctx, in.OfficeURL+"/public-api/v1/tenant", 64<<10)
		var org struct {
			Name    string `json:"name"`
			Profile struct {
				DisplayName string `json:"displayName"`
			} `json:"profile"`
		}
		if err == nil {
			err = json.Unmarshal(raw, &org)
		}
		if err != nil {
			return brand{}, err
		}
		b := brand{Name: oneLine(org.Profile.DisplayName, maxOrgName)}
		if b.Name == "" {
			b.Name = oneLine(org.Name, maxOrgName)
		}
		if logo, err := s.fetch(ctx, in.OfficeURL+"/public-api/v1/tenant/pictures/logo", maxLogo); err == nil {
			if kind := http.DetectContentType(logo); slices.Contains([]string{"image/png", "image/jpeg", "image/webp", "image/gif"}, kind) {
				b.Logo, b.LogoType = logo, kind
			}
		}
		return b, nil
	})
	if err != nil {
		s.log.Warn("the name and the logo of an organization were not read", "installation", in.ID, "error", err)
	}
	return b
}

func (s *service) fetch(ctx context.Context, address string, most int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	res, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("it answered %d", res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, most+1))
	if err == nil && int64(len(raw)) > most {
		return nil, fmt.Errorf("it is over %d bytes", most)
	}
	return raw, err
}
