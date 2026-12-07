package lab

import (
	"html"
	"regexp"
	"strconv"
	"strings"
)

var critConversion = regexp.MustCompile(`每拥有1%的初始暴击伤害[，,]初始暴击率提升([0-9]+(?:\.[0-9]+)?)%`)

func initialCritConversion(skills []Skill) float64 {
	for _, s := range skills {
		for _, it := range s.Items {
			if m := critConversion.FindStringSubmatch(it.Text); m != nil {
				ratio, _ := strconv.ParseFloat(m[1], 64)
				return ratio
			}
		}
	}
	return 0
}

var (
	controlLayout = regexp.MustCompile(`\{LAYOUT_CONSOLECONTROLLER#[^}]*\}\{LAYOUT_FALLBACK#([^}]*)\}`)
	singleLayout  = regexp.MustCompile(`\{LAYOUT_[A-Z_]+#([^}]*)\}`)
	gameIcon      = regexp.MustCompile(`<IconMap:([^>]+)>`)
	gameTag       = regexp.MustCompile(`(?i)</?(?:color|span|term|b|i|u)(?:[=\s][^<>]*)?>`)
	lineBreak     = regexp.MustCompile(`(?i)<br\s*/?>`)
)

func gameText(s string) string {
	s = html.UnescapeString(s)
	s = controlLayout.ReplaceAllString(s, "$1")
	s = singleLayout.ReplaceAllString(s, "$1")
	s = gameIcon.ReplaceAllStringFunc(s, func(tag string) string {
		icon := strings.TrimSuffix(strings.TrimPrefix(tag, "<IconMap:Icon_"), ">")
		var name string
		switch {
		case icon == "Normal":
			name = "普攻"
		case icon == "Evade":
			name = "闪避"
		case icon == "Switch":
			name = "切换代理人"
		case strings.HasPrefix(icon, "SpecialReady"):
			name = "强化特殊技"
		case icon == "Special":
			name = "特殊技"
		case strings.HasPrefix(icon, "Ult"):
			name = "终结技"
		default:
			name = "对应招式"
		}
		return "〔" + name + "〕"
	})
	s = lineBreak.ReplaceAllString(s, "\n")
	s = gameTag.ReplaceAllString(s, "")
	return strings.TrimSpace(strings.NewReplacer(`\r\n`, "\n", `\n`, "\n", "\r\n", "\n").Replace(s))
}

func formatSkills(skills []Skill, includeDetails bool) {
	for j := range skills {
		s := &skills[j]
		if len(s.Items) == 0 {
			for _, old := range s.Details {
				title, text, ok := strings.Cut(old, " ")
				if !ok {
					title, text = "", old
				}
				s.Items = append(s.Items, SkillItem{Title: title, Text: text})
			}
		}
		s.Details = nil
		for i := range s.Items {
			it := &s.Items[i]
			it.Title, it.Text = gameText(it.Title), gameText(it.Text)
			if includeDetails {
				s.Details = append(s.Details, strings.TrimSpace(it.Title+" "+it.Text))
			}
		}
	}
}

func formatPotentialStages(stages []PotentialStage) {
	for i := range stages {
		stage := &stages[i]
		stage.Name = gameText(stage.Name)
		for j := range stage.Skills {
			skill := &stage.Skills[j]
			skill.Summary = gameText(skill.Summary)
			for k := range skill.Items {
				item := &skill.Items[k]
				item.Title, item.Text = gameText(item.Title), gameText(item.Text)
			}
		}
	}
}
