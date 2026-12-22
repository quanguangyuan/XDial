//go:build harmony && arm64

package main

import (
	"encoding/json"

	"github.com/kafeifei/xdial/core/config"
)

type homeScene struct {
	Icon         string `json:"icon"`
	Target       string `json:"target"`
	Rules        int    `json:"count"`
	BindingCount int    `json:"bindingCount"` // Settings lists all bindings, including those matching the default line.
	Account      string `json:"account"`
}

func homeAccounts(p *config.Profile) []homeAccount {
	accounts := []homeAccount{}
	for _, l := range p.Lines {
		if l.Type != config.LineTypeVPN || !l.Enabled {
			continue
		}
		account := homeAccount{ID: l.ID, Name: l.Name}
		if l.VPNPassword != "" {
			account.User = l.VPNUsername
		}
		accounts = append(accounts, account)
	}
	return accounts
}

// The UI receives a projection, never passwords, rule URLs or gateway addresses.
func homeView(p *config.Profile, accounts []homeAccount) (string, error) {
	type choice struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	selected := p.ActiveScenarioID
	scenes := []choice{}
	cards := []homeScene{}
	for _, s := range p.Scenarios {
		card := homeScene{Icon: s.Icon, Target: s.DefaultLineID, BindingCount: len(s.Bindings)}
		switch card.Icon {
		case "office", "regional", "travel", "home", "harbor", "hongkong":
		default:
			card.Icon = ""
		}
		if line := p.FindLine(s.DefaultLineID); line != nil {
			if line.Name != "" {
				card.Target = line.Name
			}
			if line.Type == config.LineTypeDirect && line.Name == "" {
				card.Target = "直连"
			}
			if card.Icon == "" && line.Type != config.LineTypeDirect {
				card.Icon = "regional"
			}
		} else if s.DefaultLineID == "direct" {
			card.Target = "直连"
		}
		for _, b := range s.Bindings {
			if b.RuleSetID == "xdial-connectivity-direct" || b.RuleSetID == "xdial-connectivity-anyconnect" {
				continue
			}
			// Android HomeCard infers the icon from the configured exits, independently of the summary count.
			if card.Icon == "" {
				if line := p.FindLine(b.LineID); line != nil && line.Type != config.LineTypeDirect {
					card.Icon = "office"
				}
			}
			if rule := p.FindRuleSet(b.RuleSetID); rule != nil && rule.Enabled && b.LineID != s.DefaultLineID {
				card.Rules++
			}
		}
		if card.Icon == "" {
			card.Icon = "wifi"
		}
		scenes = append(scenes, choice{s.ID, s.Name})
		current := *p
		current.ActiveScenarioID = s.ID
		if l := current.ActiveVPNLine(); l != nil {
			card.Account = l.ID
		}
		cards = append(cards, card)
	}

	out, err := json.Marshal(map[string]any{
		"scenarios": scenes, "cards": cards, "accounts": accounts, "selected": selected,
		"lineCount": len(p.Lines), "ruleCount": len(p.RuleSets),
	})
	return string(out), err
}
