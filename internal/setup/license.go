package setup

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"github.com/MicahParks/emailauthn"
	licensev1 "github.com/MicahParks/emailauthn/gen/emailauthn/license/v1"
	"github.com/MicahParks/emailauthn/internal/license"
)

type License string

const (
	LicenseCommercial License = "commercial"
	LicenseCommunity  License = "community"
	LicenseFreeTrial  License = "free-trial"

	BuyURI = "https://emailauthn.com/buy"
)

type LicenseOption struct {
	License     License  `json:"license"`
	Title       string   `json:"title"`
	TextTitle   string   `json:"text_title"`
	TextID      string   `json:"text_id"`
	Summary     string   `json:"summary"`
	Points      []string `json:"points"`
	KeyRequired bool     `json:"key_required,omitempty"`
	BuyURI      string   `json:"buy_uri,omitempty"`
}

func LicenseOptions() []LicenseOption {
	return []LicenseOption{
		{
			License:   LicenseCommercial,
			Title:     "Commercial",
			TextTitle: "Hypoxia Commercial License 1.0.0",
			TextID:    "LicenseRef-Hypoxia-Commercial-1.0.0",
			Summary:   "For a company the free licenses do not cover: 100 or more employees and independent contractors, or 1,000,000 USD (2019, adjusted for inflation) or more in total revenue in the prior tax year, counting every organization it controls, is controlled by, or shares control with.",
			Points: []string{
				"A license key grants it, and states the date your updates end: the license covers every version released before that date, forever.",
				"Run as many copies as your own purposes need, and change the source code.",
				"Use it as the sign-in for your own products: the people who use it only through them need no license.",
				"Not giving copies to others, hosting it for another organization, reselling it, or making a product that competes with it.",
			},
			KeyRequired: true,
			BuyURI:      BuyURI,
		},
		{
			License:   LicenseCommunity,
			Title:     "Community",
			TextTitle: "Hypoxia Community License 1.0.0",
			TextID:    "LicenseRef-Hypoxia-Community-1.0.0",
			Summary:   "Free for personal use, small businesses, nonprofits, and the public sector.",
			Points: []string{
				"Any noncommercial purpose, and personal use with no anticipated commercial application: study, hobby projects, research.",
				"A company with fewer than 100 employees and independent contractors, and less than 1,000,000 USD (2019, adjusted for inflation) in total revenue in the prior tax year, counting every organization it controls, is controlled by, or shares control with.",
				"A charity, school, public research organization, public safety or health organization, environmental protection organization, or government institution, at any size.",
				"Not distributing copies, or providing others a product that competes with EmailAuthn.",
			},
		},
		{
			License:   LicenseFreeTrial,
			Title:     "Free Trial",
			TextTitle: "PolyForm Free Trial License 1.0.0",
			TextID:    "LicenseRef-PolyForm-Free-Trial-1.0.0",
			Summary:   "Evaluating whether EmailAuthn suits a particular application, for less than 32 consecutive calendar days.",
			Points: []string{
				"For you or your company, at any size.",
				"It covers the day it started and the 30 days after it; the instance is told that day.",
				"Not distributing copies.",
				"When it ends, choose Community if it covers you, or buy a license key.",
			},
		},
	}
}

type KeyState string

const (
	KeyValid        KeyState = "valid"
	KeyInvalid      KeyState = "invalid"
	KeyUpdatesEnded KeyState = "updates_ended"
	KeyRevoked      KeyState = "revoked"
)

type KeyReport struct {
	State   KeyState
	License *licensev1.License
}

func (s *Service) VerifyKey(key string) (KeyReport, error) {
	store, err := license.Open(license.Options{
		Choice:    license.Choice{Key: key},
		PublicKey: s.publicKey,
		Revoked:   s.revoked,
		Released:  s.released,
		Now:       s.now,
	})
	if errors.Is(err, license.ErrInvalid) || key == "" {
		return KeyReport{State: KeyInvalid}, nil
	}
	if err != nil {
		return KeyReport{}, err
	}
	status := store.Status()
	report := KeyReport{License: status.License}
	switch status.State {
	case license.Licensed:
		report.State = KeyValid
	case license.UpdatesEnded:
		report.State = KeyUpdatesEnded
	case license.Revoked:
		report.State = KeyRevoked
	default:
		return KeyReport{State: KeyInvalid}, nil
	}
	return report, nil
}

func (r KeyReport) Problem() string {
	switch r.State {
	case KeyValid:
		return ""
	case KeyUpdatesEnded:
		return fmt.Sprintf("the license key for %s is valid, and its updates ended on %s, before this version was released: renew it, or run a version released before that day", r.License.GetLicensee(), updateEnd(r.License))
	case KeyRevoked:
		return fmt.Sprintf("the license key for %s was revoked: use another key, or a free license if one covers you", r.License.GetLicensee())
	default:
		return "the license key does not verify: paste the whole key, from EMAILAUTHN-1. to its end"
	}
}

func updateEnd(l *licensev1.License) string {
	return l.GetUpdateEndTime().AsTime().UTC().Format(time.DateOnly)
}

func (s *Service) LicenseText(id string) (string, error) {
	for _, option := range LicenseOptions() {
		if option.TextID == id || string(option.License) == id {
			text, err := fs.ReadFile(emailauthn.Licenses, "LICENSES/"+option.TextID+".md")
			if err != nil {
				return "", err
			}
			return string(text), nil
		}
	}
	return "", fmt.Errorf("%q is not a license: commercial, community, or free-trial", id)
}

type LicenseChoice struct {
	License      License           `json:"license"`
	Title        string            `json:"title"`
	Licensee     string            `json:"licensee,omitempty"`
	UpdateEnd    string            `json:"update_end,omitempty"`
	TrialStart   string            `json:"trial_start,omitempty"`
	TrialLastDay string            `json:"trial_last_day,omitempty"`
	Variables    map[string]string `json:"variables"`
}

type LicenseProblem string

func (p LicenseProblem) Error() string {
	return string(p)
}

func (s *Service) ChooseLicense(l License, key, trialStart string) (LicenseChoice, error) {
	key, trialStart = strings.TrimSpace(key), strings.TrimSpace(trialStart)
	var option LicenseOption
	for _, o := range LicenseOptions() {
		if o.License == l {
			option = o
		}
	}
	switch {
	case option.License == "":
		return LicenseChoice{}, LicenseProblem(fmt.Sprintf("%q is not a license: commercial, community, or free-trial", l))
	case key != "" && !option.KeyRequired:
		return LicenseChoice{}, LicenseProblem("a license key grants the Commercial license: choose commercial, or leave the key out")
	case trialStart != "" && l != LicenseFreeTrial:
		return LicenseChoice{}, LicenseProblem("a Free Trial start date goes with Free Trial alone")
	}
	choice := LicenseChoice{
		License:   l,
		Title:     option.Title,
		Variables: map[string]string{licenseKey: "", licenseFree: "", licenseTrialStart: ""},
	}
	switch l {
	case LicenseCommercial:
		if key == "" {
			return LicenseChoice{}, LicenseProblem(fmt.Sprintf("the Commercial license needs its license key, the whole key from EMAILAUTHN-1. to its end; without one yet, buy one at %s and start on Free Trial meanwhile", BuyURI))
		}
		report, err := s.VerifyKey(key)
		if err != nil {
			return LicenseChoice{}, err
		}
		if report.State != KeyValid {
			return LicenseChoice{}, LicenseProblem(report.Problem())
		}
		choice.Licensee = report.License.GetLicensee()
		choice.UpdateEnd = updateEnd(report.License)
		choice.Variables[licenseKey] = key
	case LicenseCommunity:
		choice.Variables[licenseFree] = string(license.Community)
	case LicenseFreeTrial:
		if trialStart == "" {
			trialStart = s.Today()
		}
		t, ok := s.trial(trialStart)
		if !ok {
			return LicenseChoice{}, LicenseProblem(fmt.Sprintf("%q is not a date such as %s", trialStart, s.Today()))
		}
		if t.ended {
			return LicenseChoice{}, LicenseProblem(t.problem())
		}
		choice.TrialStart = trialStart
		choice.TrialLastDay = t.lastDay
		choice.Variables[licenseFree] = string(license.FreeTrial)
		choice.Variables[licenseTrialStart] = trialStart
	}
	return choice, nil
}

type trial struct {
	start   string
	lastDay string
	ended   bool
}

func (s *Service) trial(start string) (trial, bool) {
	c, err := license.ParseChoice("", string(license.FreeTrial), start)
	if err != nil {
		return trial{}, false
	}
	end := c.TrialEnd()
	return trial{start: start, lastDay: end.AddDate(0, 0, -1).Format(time.DateOnly), ended: !s.now().Before(end)}, true
}

func (t trial) problem() string {
	return fmt.Sprintf("this Free Trial started on %s and ended after %s: choose Community if it covers you, or enter a license key", t.start, t.lastDay)
}
