package lab

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/text/unicode/norm"
)

type recordText string

func (s *recordText) UnmarshalJSON(b []byte) error {
	if bytes.Equal(b, []byte("null")) {
		return nil
	}
	if len(b) > 0 && b[0] == '"' {
		var v string
		if err := json.Unmarshal(b, &v); err != nil {
			return err
		}
		*s = recordText(v)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*s = recordText(n)
	return nil
}
func (s recordText) integer() int { n, _ := strconv.Atoi(string(s)); return n }
func (s recordText) stat() (float64, bool) {
	text := strings.TrimSpace(strings.ReplaceAll(norm.NFKC.String(string(s)), ",", ""))
	n, err := strconv.ParseFloat(strings.TrimSuffix(text, "%"), 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return 0, false
	}
	if strings.HasSuffix(text, "%") {
		n /= 100
	}
	return math.Round(n*1e8) / 1e8, true
}

type recordProp struct {
	Name             string     `json:"property_name"`
	ID               recordText `json:"property_id"`
	Base, Add, Final recordText
	Valid            *bool
}
type recordDisc struct {
	Name, Icon, Rarity string
	Level              int
	Slot               int          `json:"equipment_type"`
	Main               []recordProp `json:"main_properties"`
	Properties         []recordProp
	Set                struct{ Name, Desc1, Desc2 string } `json:"equip_suit"`
}
type recordEngine struct {
	Name, Icon, Rarity string
	Star               int
	Level              *int
	Profession         recordText
	Main               []recordProp `json:"main_properties"`
	Properties         []recordProp
	Title              string `json:"talent_title"`
	Description        string `json:"talent_content"`
}
type recordPlan struct {
	Properties []struct {
		ID   recordText
		Name string `json:"full_name"`
	} `json:"plan_effective_property_list"`
	Hits    *int `json:"valid_property_cnt"`
	Special bool `json:"plan_only_special_property"`
}
type recordAgent struct {
	ID, Level, Rank int
	Rarity          string
	Name            string     `json:"name_mi18n"`
	FullName        string     `json:"full_name_mi18n"`
	Portrait        string     `json:"role_square_url"`
	Banner          string     `json:"role_vertical_painting_url"`
	Faction         string     `json:"camp_name_mi18n"`
	Element         recordText `json:"element_type"`
	Profession      recordText `json:"avatar_profession"`
	Properties      []recordProp
	Weapon          *recordEngine
	Equip           []recordDisc
	Plan            *recordPlan `json:"equip_plan_info"`
	Skills          []struct {
		Kind  recordText `json:"skill_type"`
		Level int
		Items []SkillItem
	}
	Awakening *struct {
		Has    bool `json:"has_awaken_system"`
		Level  int  `json:"awaken_level"`
		Max    int  `json:"awaken_max_level"`
		Stages []struct {
			Level  int    `json:"awaken_level"`
			Name   string `json:"level_show_name"`
			Skills []struct {
				Kind    recordText  `json:"skill_type"`
				Summary string      `json:"awaken_simple_info"`
				Items   []SkillItem `json:"skill_items"`
			} `json:"awaken_skill_items"`
		} `json:"skill_awaken_items"`
	} `json:"skill_awaken"`
}

var propertyKeys = map[int]string{
	20103: "critical_rate",
	21103: "critical_damage",
	31203: "anomaly_proficiency",
	31402: "anomaly_mastery_bonus",
	30502: "energy_regen",
	12202: "impact",
	11101: "hp",
	12101: "attack",
	13101: "defense",
	23101: "penetration",
	11103: "hp",
	12103: "attack",
	13103: "defense",
	23203: "penetration",
	11102: "hp_bonus",
	12102: "attack_bonus",
	13102: "defense_bonus",
	23103: "penetration_radio",
	31503: "physical_damage_bonus",
	31603: "fire_damage_bonus",
	31703: "ice_damage_bonus",
	31803: "electric_damage_bonus",
	31903: "ether_damage_bonus",
	32303: "wind_damage_bonus",
}
var panelKeys = map[int]string{
	1:   "hp",
	2:   "attack",
	3:   "defense",
	4:   "impact",
	5:   "critical_rate",
	6:   "critical_damage",
	7:   "anomaly_mastery",
	8:   "anomaly_proficiency",
	9:   "penetration_radio",
	11:  "energy_regen",
	232: "penetration",
	315: "physical_damage_bonus",
	316: "fire_damage_bonus",
	317: "ice_damage_bonus",
	318: "electric_damage_bonus",
	319: "ether_damage_bonus",
	323: "wind_damage_bonus",
}
var skillKinds = map[int]string{0: "basic_attack", 1: "special_attack", 2: "dodge", 3: "chain_attack", 5: "core_skill", 6: "assist"}
var professions = map[int]string{1: "attack", 2: "stun", 3: "anomaly", 4: "support", 5: "defense", 6: "rupture", 7: "armorer"}
var elements = map[int]string{200: "physical", 201: "fire", 202: "ice", 203: "electric", 204: "wind", 205: "ether", 300: "lumiflux"}
var substatKeys = map[string]string{"生命值": "hp", "攻击力": "attack", "防御力": "defense", "生命值百分比": "hp_bonus", "攻击力百分比": "attack_bonus", "防御力百分比": "defense_bonus", "暴击率": "critical_rate", "暴击伤害": "critical_damage", "穿透值": "penetration", "异常精通": "anomaly_proficiency"}

func (r recordDisc) disc() Disc {
	d := Disc{Set: r.Set.Name, Slot: r.Slot, Level: r.Level, Icon: r.Icon, Rarity: r.Rarity, Main: Stats{}, Sub: Stats{}}
	for _, section := range []struct {
		name  string
		props []recordProp
		stats Stats
	}{{"main", r.Main, d.Main}, {"sub", r.Properties, d.Sub}} {
		for _, p := range section.props {
			k := propertyKeys[p.ID.integer()]
			v, ok := p.Base.stat()
			if !ok || k == "" {
				d.Unknown = append(d.Unknown, fmt.Sprintf("%s %s (%s): %s", section.name, p.Name, p.ID, p.Base))
				continue
			}
			section.stats[k] = v
			if section.name == "sub" {
				d.SubOrder.Roster = append(d.SubOrder.Roster, k)
				if n, e := strconv.Atoi(string(p.Add)); e == nil && n >= 0 {
					if d.SubUpgrades == nil {
						d.SubUpgrades = map[string]SubUpgrade{}
					}
					d.SubUpgrades[k] = SubUpgrade{Count: n}
				}
			}
		}
	}
	if len(d.Sub) != len(r.Properties) {
		d.SubOrder.Roster = nil
	}
	return d
}
func (r recordAgent) plan() *EffectivePlan {
	p := r.Plan
	if p == nil {
		return nil
	}
	out := &EffectivePlan{Properties: []string{}, Substats: map[string]bool{}, ReportedHits: p.Hits, SpecialOnly: p.Special}
	complete := p.Properties != nil
	keys := map[string]bool{}
	for _, v := range p.Properties {
		out.Properties = append(out.Properties, v.Name)
		k := propertyKeys[v.ID.integer()]
		if k == "" {
			k = substatKeys[strings.TrimSuffix(v.Name, "数值")]
		}
		if k != "" {
			keys[k] = true
		} else {
			complete = false
		}
	}
	if complete {
		for _, k := range substatKeys {
			out.Substats[k] = false
		}
	}
	for _, d := range r.Equip {
		for _, p := range d.Properties {
			if k := propertyKeys[p.ID.integer()]; k != "" && p.Valid != nil {
				out.Substats[k] = *p.Valid
			}
		}
	}
	for k := range keys {
		out.Substats[k] = true
	}
	return out
}
func (r recordAgent) member() Member {
	m := Member{Base: Stats{}, Final: Stats{}, Sets: map[string]SetDescription{}}
	a := Agent{
		Name: r.FullName, ShortName: r.Name, GameID: r.ID,
		Rank: r.Rank, Level: r.Level, Rarity: r.Rarity,
		Portrait: r.Portrait, Banner: r.Banner, Faction: r.Faction,
		Element: elements[r.Element.integer()], Specialty: professions[r.Profession.integer()],
		EffectivePlan: r.plan(), Panel: map[string]string{},
	}
	if a.Name == "" {
		a.Name = r.Name
	}
	for _, p := range r.Properties {
		a.Panel[p.Name] = string(p.Final)
		a.PanelStats = append(a.PanelStats, PanelStat{p.Name, string(p.Base), string(p.Add), string(p.Final)})
		k := panelKeys[p.ID.integer()]
		if p.Name == "锐暴伤害" {
			k = "sharp_crit_damage"
		}
		if k == "" {
			continue
		}
		if v, ok := p.Base.stat(); ok {
			m.Base[k] = v
		}
		if v, ok := p.Final.stat(); ok {
			m.Final[k] = v
		}
	}
	for _, s := range r.Skills {
		a.Skills = append(a.Skills, Skill{Kind: skillKinds[s.Kind.integer()], Level: s.Level, Items: s.Items})
	}
	if w := r.Weapon; w != nil {
		a.Engine, a.EngineRank, a.EngineIcon, a.EngineRarity = w.Name, w.Star, w.Icon, w.Rarity
		if w.Level != nil {
			a.EngineLevelKnown = true
			a.EngineLevel = *w.Level
		}
		stats := func(ps []recordProp) []EngineStat {
			var o []EngineStat
			for _, p := range ps {
				o = append(o, EngineStat{p.Name, string(p.Base)})
			}
			return o
		}
		a.EngineDetail = &EngineDetail{Specialty: professions[w.Profession.integer()], Main: stats(w.Main), Advanced: stats(w.Properties), Title: w.Title, Description: w.Description}
	}
	if v := r.Awakening; v != nil {
		n := 0
		a.PotentialMax = &n
		if v.Has {
			a.PotentialMax = &v.Max
			a.Potential = &v.Level
			for _, st := range v.Stages {
				p := PotentialStage{Level: st.Level, Name: st.Name}
				for _, s := range st.Skills {
					p.Skills = append(p.Skills, PotentialSkill{Kind: skillKinds[s.Kind.integer()], Summary: s.Summary, Items: s.Items})
				}
				a.PotentialStages = append(a.PotentialStages, p)
			}
			slices.SortFunc(a.PotentialStages, func(a, b PotentialStage) int { return a.Level - b.Level })
		}
	}
	for _, d := range r.Equip {
		m.Discs = append(m.Discs, d.disc())
		m.Sets[d.Set.Name] = SetDescription{Name: d.Set.Name, Two: d.Set.Desc1, Four: d.Set.Desc2}
	}
	m.Agent = a
	return m
}
