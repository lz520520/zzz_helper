package lab

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
	"zzz_helper/modules/zzz/data"
	"zzz_helper/modules/zzz/models"
	"zzz_helper/res"
)

type Stats map[string]float64

type Disc struct {
	Icon        string                `json:"icon,omitempty"`
	Rarity      string                `json:"rarity,omitempty"`
	Unknown     []string              `json:"unknown,omitempty"`
	Unverified  bool                  `json:"unverified,omitempty"`
	LastOwner   string                `json:"lastOwner,omitempty"`
	ID          string                `json:"id,omitempty"`
	Set         string                `json:"set"`
	Slot        int                   `json:"slot"`
	Level       int                   `json:"level"`
	Main        Stats                 `json:"main"`
	Sub         Stats                 `json:"sub"`
	SubOrder    SubstatOrder          `json:"subOrder,omitzero"`
	SubUpgrades map[string]SubUpgrade `json:"subUpgrades,omitempty"`
	Owner       string                `json:"owner,omitempty"`
	Image       string                `json:"image,omitempty"`
}

type Skill struct {
	Kind    string      `json:"kind"`
	Level   int         `json:"level"`
	Details []string    `json:"details,omitempty"`
	Items   []SkillItem `json:"items,omitempty"`
}
type SkillItem struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}
type PotentialSkill struct {
	Kind    string      `json:"kind"`
	Summary string      `json:"summary,omitempty"`
	Items   []SkillItem `json:"items,omitempty"`
}
type PotentialStage struct {
	Level  int              `json:"level"`
	Name   string           `json:"name,omitempty"`
	Skills []PotentialSkill `json:"skills,omitempty"`
}
type PanelStat struct {
	Name  string `json:"name"`
	Base  string `json:"base"`
	Add   string `json:"add"`
	Final string `json:"final"`
}
type EngineStat struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}
type EngineDetail struct {
	Specialty   string       `json:"specialty"`
	Main        []EngineStat `json:"main,omitempty"`
	Advanced    []EngineStat `json:"advanced,omitempty"`
	Title       string       `json:"title,omitempty"`
	Description string       `json:"description,omitempty"`
}
type Agent struct {
	Potential        *int             `json:"potential,omitempty" jsonschema:"observed unlocked potential stage, zero is locked, omitted is unknown"`
	PotentialMax     *int             `json:"potentialMax,omitempty" jsonschema:"maximum potential stage reported by the battle record, zero when the agent has no awakening system"`
	PotentialStages  []PotentialStage `json:"potentialStages,omitempty" jsonschema:"battle record descriptions grouped by awakening stage, including previews of locked stages when supplied"`
	EngineLevelKnown bool             `json:"engineLevelKnown,omitempty" jsonschema:"distinguishes an explicitly observed level zero from a missing W-engine level"`
	Promotion        *int             `json:"promotion,omitempty" jsonschema:"character promotion stage 0 to 5; matters on the five level boundaries"`
	EnginePromotion  *int             `json:"enginePromotion,omitempty" jsonschema:"W-engine promotion stage 0 to 5"`
	EffectivePlan    *EffectivePlan   `json:"effectivePlan,omitempty"`
	EffectiveHits    *AffixHits       `json:"effectiveHits,omitempty"`
	ShortName        string           `json:"shortName,omitempty"`
	Rarity           string           `json:"rarity,omitempty"`
	Faction          string           `json:"faction,omitempty"`
	Portrait         string           `json:"portrait,omitempty"`
	Banner           string           `json:"banner,omitempty"`
	EngineIcon       string           `json:"engineIcon,omitempty"`
	EngineRarity     string           `json:"engineRarity,omitempty"`
	EngineDetail     *EngineDetail    `json:"engineDetail,omitempty"`
	PanelStats       []PanelStat      `json:"panelStats,omitempty"`
	Updated          string           `json:"updated,omitempty"`
	Skills           []Skill          `json:"skills,omitempty"`
	EngineLevel      int              `json:"engineLevel,omitempty"`
	Name             string           `json:"name"`
	GameID           int              `json:"gameId,omitempty"`
	Level            int              `json:"level,omitempty"`
	Rank             int              `json:"rank"`
	Engine           string           `json:"engine,omitempty"`
	EngineRank       int              `json:"engineRank,omitempty"`
	Element          string           `json:"element,omitempty"`
	Specialty        string           `json:"specialty,omitempty"`
	// Optional baseline before equipment and passives; the battle record panel already includes both.
	Recorded *RecordedBase          `json:"recorded,omitempty"`
	Base     *models.AgentAttribute `json:"base,omitempty"`
	Panel    map[string]string      `json:"panel,omitempty"`
}

type Weights struct {
	models.RotationConditions
	Contextual       bool               `json:"contextual,omitempty"`       // Match these conditions independently of the account's free-text scenario label.
	MatchedReference string             `json:"matchedReference,omitempty"` // Eligible hand beneath a saved general override.
	ForReference     string             `json:"forReference,omitempty" jsonschema:"limit this saved damage mix to the named eligible reference rotation"`
	triggerStep      int                // One-based position when evaluating a single reference action.
	OptIn            bool               `json:"optIn,omitempty"`
	Sequence         *RotationSequence  `json:"sequence,omitempty"`
	WindowSteps      map[string][]int   `json:"windowSteps,omitempty" jsonschema:"active stacks at each step of the selected preset, excluding manually overridden windows"`
	Reference        string             `json:"reference,omitempty"`
	AttackAlly       bool               `json:"attackAlly,omitempty"`
	Agent            string             `json:"agent"`
	Scenario         string             `json:"scenario"`
	Shares           map[string]float64 `json:"shares"`
	Source           string             `json:"source,omitempty"`
	Reason           string             `json:"reason"`
	Updated          string             `json:"updated,omitempty"`
}

var Moves = []string{"basic", "dash", "dodge", "special", "special.ex", "chain", "ultimate", "assist", "assist.followup", "follow_up", "other"}

var moveVariants = map[string][]string{"「席德」": {"basic.slaughter", "basic.downfall"}}

type StatDef struct {
	Key     string  `json:"key"`
	Label   string  `json:"label"`
	Percent bool    `json:"percent"`
	Roll    float64 `json:"roll,omitempty"`
}

var StatDefs = []StatDef{
	{"attack", "攻击力", false, data.BaseDriverDiskSubStat.Attack}, {"attack_bonus", "攻击力", true, data.BaseDriverDiskSubStat.AttackBonus},
	{"critical_rate", "暴击率", true, data.BaseDriverDiskSubStat.CriticalRate}, {"critical_damage", "暴击伤害", true, data.BaseDriverDiskSubStat.CriticalDamage},
	{"penetration", "穿透值", false, data.BaseDriverDiskSubStat.Penetration}, {"penetration_radio", "穿透率", true, 0},
	{"anomaly_proficiency", "异常精通", false, data.BaseDriverDiskSubStat.AnomalyProficiency}, {"anomaly_mastery_bonus", "异常掌控", true, 0},
	{"hp", "生命值", false, data.BaseDriverDiskSubStat.HP}, {"hp_bonus", "生命值", true, data.BaseDriverDiskSubStat.HPBonus},
	{"defense", "防御力", false, data.BaseDriverDiskSubStat.Defense}, {"defense_bonus", "防御力", true, data.BaseDriverDiskSubStat.DefenseBonus},
	{"impact", "冲击力", true, 0}, {"energy_regen", "能量自动回复", true, 0},
	{"ice_damage_bonus", "冰属性伤害加成", true, 0}, {"fire_damage_bonus", "火属性伤害加成", true, 0},
	{"physical_damage_bonus", "物理伤害加成", true, 0}, {"ether_damage_bonus", "以太伤害加成", true, 0},
	{"electric_damage_bonus", "电属性伤害加成", true, 0}, {"wind_damage_bonus", "风属性伤害加成", true, 0},
}

type Catalog struct {
	SetDescriptions map[string]SetDescription
	Agents          data.SAgentInfo
	Engines         data.SEngineInfo
	Sets            models.SDriversInfo
}

func LoadCatalog(dir string) (*Catalog, error) {
	c := new(Catalog)
	for name, target := range map[string]any{"agents.yml": &c.Agents, "engines.yml": &c.Engines, "driver.yml": &c.Sets} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if dir == "" || os.IsNotExist(err) {
			b, err = res.Catalog.ReadFile(name)
		}
		if err != nil {
			return nil, err
		}
		if err = yaml.Unmarshal(b, target); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	b, err := os.ReadFile(filepath.Join(dir, "agent_skills.json"))
	if dir == "" || os.IsNotExist(err) {
		b, err = res.Catalog.ReadFile("agent_skills.json")
	}
	if err != nil {
		return nil, err
	}
	var skills map[string][]models.SkillTechnique
	if err := json.Unmarshal(b, &skills); err != nil {
		return nil, fmt.Errorf("agent_skills.json: %w", err)
	}
	for i := range c.Agents {
		agent := &c.Agents[i]
		for j, t := range agent.Techniques {
			if t.Name == "" || t.Skill != "core_skill" || t.MinRank < 0 || t.MinRank > 6 || t.Condition == "" || !slices.Contains(Moves, t.Move) || len(t.Rows) == 0 ||
				slices.ContainsFunc(agent.Techniques[:j], func(prev models.SkillTechnique) bool { return prev.Name == t.Name }) ||
				slices.ContainsFunc(skills[agent.Name], func(active models.SkillTechnique) bool { return active.Name == t.Name }) {
				return nil, fmt.Errorf("%s 的核心技伤害条目 %q 无效或重复", agent.Name, t.Name)
			}
			for _, row := range t.Rows {
				values := row.Damage
				if len(row.Summon) > 0 {
					values = row.Summon
				}
				if row.Name == "" || len(values) != 7 || slices.ContainsFunc(values, func(v *float64) bool { return v == nil || *v <= 0 }) {
					return nil, fmt.Errorf("%s · %s 缺少初始至 F 的核心技伤害倍率", agent.Name, t.Name)
				}
			}
		}
		agent.Techniques = slices.Concat(skills[agent.Name], agent.Techniques)
		if agent.Summon != nil && !agent.Summon.Valid(agent.CombatEffects) {
			return nil, fmt.Errorf("%s 的召唤物继承或加成数据不完整", agent.Name)
		}
		for _, t := range agent.Techniques {
			for _, row := range t.Rows {
				if len(row.Summon) > 0 && (agent.Summon == nil || len(row.Damage) > 0) {
					return nil, fmt.Errorf("%s · %s 的召唤物伤害来源无效", agent.Name, t.Name)
				}
				if !slices.Contains([]string{"", "hp", "anomaly_proficiency"}, row.ScaleStat) {
					return nil, fmt.Errorf("%s · %s 的伤害属性来源无效", agent.Name, t.Name)
				}
				for rank, factor := range row.RankMultiplier {
					if rank < 1 || rank > 6 || factor <= 0 {
						return nil, fmt.Errorf("%s · %s 的影画倍率无效", agent.Name, t.Name)
					}
				}
			}
		}
		if err := agent.ValidateReactionEvents(); err != nil {
			return nil, err
		}
		if err := agent.ValidateCombat(); err != nil {
			return nil, err
		}
		for _, preset := range agent.Rotation.Presets() {
			for j := range preset.Actions {
				action := &preset.Actions[j]
				if action.Technique == "" {
					continue
				}
				tech, row := agent.TechniqueRow(action.Technique, action.Stage)
				if row == nil || len(row.Damage) == 0 || len(action.Multipliers) != 0 {
					return nil, fmt.Errorf("%s · %s 缺少唯一的逐级伤害倍率来源", agent.Name, action.Technique)
				}
				action.Skill = tech.Skill
				action.TechniqueRule, action.RateRow = tech, row
				if action.Element == "" {
					action.Element = tech.Element
				}
				if action.Element == "" || tech.Element != "" && tech.Element != action.Element {
					return nil, fmt.Errorf("%s · %s 需要按命中分段指定正确属性", agent.Name, action.Technique)
				}
				if action.Move == "" {
					action.Move = tech.Move
				}
				if action.Name == "" {
					action.Name = tech.Name + " · " + row.Name
				}
				for level, rate := range row.Damage {
					if rate == nil {
						return nil, fmt.Errorf("%s · %s 缺少 Lv.%d 的伤害倍率", agent.Name, action.Name, level+1)
					}
					action.Multipliers = append(action.Multipliers, *rate)
				}
			}
		}
	}
	for i := range c.Engines {
		if err := c.Engines[i].CompileConditions(); err != nil {
			return nil, fmt.Errorf("engines.yml · %s: %w", c.Engines[i].Name, err)
		}
	}
	for _, agent := range c.Agents {
		for i, rank := range agent.UnrevealedRanks {
			if rank < 1 || rank > 6 || slices.Contains(agent.UnrevealedRanks[:i], rank) || strings.TrimSpace(agent.RankNotes[rank]) == "" {
				return nil, fmt.Errorf("agents.yml · %s 的待公开影画需要唯一的 1 至 6 阶编号及对应的影画说明", agent.Name)
			}
		}
		for key, trigger := range agent.SupportEngineTriggers {
			if err := c.validateTriggerEstimate(EquipmentTriggerKey{Engine: key}, trigger.TriggerEstimate); err != nil {
				return nil, fmt.Errorf("agents.yml · %s: %w", agent.Name, err)
			}
		}
		for key, trigger := range agent.SupportSetTriggers {
			if err := c.validateTriggerEstimate(EquipmentTriggerKey{Set: key}, trigger.TriggerEstimate); err != nil {
				return nil, fmt.Errorf("agents.yml · %s: %w", agent.Name, err)
			}
		}
		if w := agent.CoreWindow; w != nil {
			if w.Condition == "" || len(w.Levels) != 7 {
				return nil, fmt.Errorf("agents.yml · %s 的核心技窗口缺少条件或逐级数据", agent.Name)
			}
			for rank := range w.RankBonuses {
				if rank < 1 || rank > 6 {
					return nil, fmt.Errorf("agents.yml · %s 的窗口影画须在 1 至 6 之间", agent.Name)
				}
			}
		}
		names := map[string]bool{}
		for _, preset := range agent.Rotation.Presets() {
			if names[preset.Name] {
				return nil, fmt.Errorf("%s 的参考手法重名：%s", agent.Name, preset.Name)
			}
			names[preset.Name] = true
			if preset.MinPotential > agent.MaxPotential || preset.MaxPotential != nil && *preset.MaxPotential > agent.MaxPotential {
				return nil, fmt.Errorf("%s 的 %s 超出已知潜能范围", agent.Name, preset.Name)
			}
			for j, name := range preset.Teammates {
				ally, err := c.Agents.GetInfo(name)
				if err != nil || ally.Name != name || name == agent.Name || slices.Contains(preset.Teammates[:j], name) {
					return nil, fmt.Errorf("%s 的 %s 含无效队友 %q", agent.Name, preset.Name, name)
				}
			}
			if err := validatePreset(agent.Name, preset); err != nil {
				return nil, fmt.Errorf("agents.yml · %s: %w", agent.Name, err)
			}
			for name, estimate := range preset.SetTriggers {
				if len(estimate.ByAction) > 0 && len(estimate.ByAction) != len(preset.Actions) {
					return nil, fmt.Errorf("%s 的 %s 套装触发档数与参考手法不符", agent.Name, name)
				}
				if err := c.validateTriggerEstimate(EquipmentTriggerKey{Set: name}, estimate); err != nil {
					return nil, fmt.Errorf("agents.yml · %s: %w", agent.Name, err)
				}
			}
			for name, estimate := range preset.EngineStacks {
				if len(estimate.ByAction) > 0 && len(estimate.ByAction) != len(preset.Actions) {
					return nil, fmt.Errorf("%s 的 %s 音擎触发档数与参考手法不符", agent.Name, name)
				}
				if err := c.validateTriggerEstimate(EquipmentTriggerKey{Engine: name}, estimate); err != nil {
					return nil, fmt.Errorf("agents.yml · %s: %w", agent.Name, err)
				}
			}
		}
		for _, effect := range agent.MoveEffects {
			if len(effect.Moves) == 0 || effect.MinRank < 0 || effect.MinRank > 6 || effect.InGame == (models.AgentAttribute{}) {
				return nil, fmt.Errorf("agents.yml · %s 的限定招式效果无效", agent.Name)
			}
			for _, move := range effect.Moves {
				if move != "*" && !slices.Contains(Moves, move) && !slices.Contains(moveVariants[agent.Name], move) {
					return nil, fmt.Errorf("agents.yml · %s 的招式 %s 未注册", agent.Name, move)
				}
			}
		}
	}
	for _, set := range c.Sets {
		keys := map[string]bool{}
		for key, t := range set.Triggers() {
			if keys[key] || strings.HasSuffix(key, "/") || strings.Contains(t.Key, "/") {
				return nil, fmt.Errorf("driver.yml · %s 的触发名称重复或无效", key)
			}
			keys[key] = true
			if t.AtMaxStacks && (t.Key == "" || set.FourTrigger == nil || set.FourTrigger.Max <= 1 || t.Max != 1 || t.Team) {
				return nil, fmt.Errorf("driver.yml · %s 的满层效果须关联可叠层的自身四件套", key)
			}
			if t.Default != nil {
				if err := c.validateTriggerEstimate(EquipmentTriggerKey{Set: key}, *t.Default); err != nil {
					return nil, fmt.Errorf("driver.yml: %w", err)
				}
			}
			if t.Label == "" || !(t.Max > 0) || t.Effect == (models.AgentAttribute{}) && t.Bonus == 0 || (t.Bonus != 0) != (len(t.Moves) > 0) || t.WearerCritThreshold < 0 {
				return nil, fmt.Errorf("driver.yml · %s 的四件套触发条件无效", set.Name)
			}
			for _, move := range t.Moves {
				if !slices.Contains(Moves, move) {
					return nil, fmt.Errorf("driver.yml · %s 的招式 %s 未注册", set.Name, move)
				}
			}
		}
		for _, b := range set.PanelBonuses {
			if !slices.Contains([]string{"", "initial_defense", "anomaly_mastery"}, b.Stat) || b.Stat == "" && b.Element == "" || b.Bonus == (models.AgentAttribute{}) || b.Minimum < 0 {
				return nil, fmt.Errorf("driver.yml · %s 的面板条件无效", set.Name)
			}
		}
		for _, effect := range slices.Concat(set.Scoped, set.Daze) {
			if effect.Pieces < 1 || effect.Pieces > 6 || effect.Bonus < 0 || len(effect.Moves) == 0 {
				return nil, fmt.Errorf("%s: invalid scoped effect", set.Name)
			}
			seen := map[string]bool{}
			for _, m := range effect.Moves {
				if !slices.Contains(Moves, m) || seen[m] {
					return nil, fmt.Errorf("%s: invalid move %q", set.Name, m)
				}
				seen[m] = true
			}
		}
	}
	for _, entry := range c.Engines {
		for _, condition := range entry.Conditions {
			if condition.Default != nil {
				if err := c.validateTriggerEstimate(EquipmentTriggerKey{Engine: entry.Name + "/" + condition.Key}, *condition.Default); err != nil {
					return nil, fmt.Errorf("engines.yml: %w", err)
				}
			}
		}
		if entry.StackDefault != nil {
			if err := c.validateTriggerEstimate(EquipmentTriggerKey{Engine: entry.Name}, *entry.StackDefault); err != nil {
				return nil, fmt.Errorf("engines.yml: %w", err)
			}
		}
	}
	return c, nil
}

func (d Disc) fingerprint() string {
	// Index every candidate with these values, including discs whose row order has never been observed.
	// OCR reads a displayed decimal; the legacy cache built values by adding rolls.
	canonical := func(stats Stats) Stats {
		out := Stats{}
		for k, v := range stats {
			out[k] = math.Round(v*1e8) / 1e8
		}
		return out
	}
	unknown := append([]string{}, d.Unknown...)
	slices.Sort(unknown)
	b, _ := json.Marshal([]any{strings.TrimSpace(d.Set), d.Slot, d.Level, canonical(d.Main), canonical(d.Sub), unknown})
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func mainAllowed(slot int, k string) bool {
	switch slot {
	case 1:
		return k == "hp"
	case 2:
		return k == "attack"
	case 3:
		return k == "defense"
	}
	if k == "attack_bonus" || k == "defense_bonus" || k == "hp_bonus" {
		return true
	}
	switch slot {
	case 4:
		return slices.Contains([]string{"critical_rate", "critical_damage", "anomaly_proficiency"}, k)
	case 5:
		return k == "penetration_radio" || strings.HasSuffix(k, "_damage_bonus")
	case 6:
		return slices.Contains([]string{"impact", "energy_regen", "anomaly_mastery_bonus"}, k)
	}
	return false
}

func (d Disc) validate() error {
	if strings.TrimSpace(d.Set) == "" || len(d.Set) > 150 || d.Slot < 1 || d.Slot > 6 || d.Level < 0 || d.Level > 15 || len(d.Main) > 1 || (len(d.Main) == 0 && len(d.Unknown) == 0) || len(d.Sub) > 4 {
		return fmt.Errorf("请核对套装名、1–6 号位、0–15 等级及主副词条数量")
	}
	for i, stats := range []Stats{d.Main, d.Sub} {
		for key, v := range stats {
			n := slices.IndexFunc(StatDefs, func(s StatDef) bool { return s.Key == key })
			if n < 0 || v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) || v > 100000 || (StatDefs[n].Percent && v > 1) {
				return fmt.Errorf("词条 %s 数值无效，百分比使用小数", key)
			}
			if i == 0 && !mainAllowed(d.Slot, key) || i == 1 && (StatDefs[n].Roll == 0 || d.Main[key] != 0) {
				return fmt.Errorf("词条 %s 不适用于该位置", key)
			}
		}
	}
	for key, upgrade := range d.SubUpgrades {
		if _, ok := d.Sub[key]; !ok || upgrade.Count < 0 || upgrade.Count > d.Level/3 {
			return fmt.Errorf("副词条 %s 的强化次数与驱动盘不符", key)
		}
	}
	for _, order := range [][]string{d.SubOrder.Game, d.SubOrder.Roster} {
		if len(order) > 0 && !completeSubOrder(order, d.Sub) {
			return fmt.Errorf("副词条顺序须与盘上每条副属性一一对应")
		}
	}
	return nil
}

func (d Disc) model() models.DriverDiskStat {
	s := models.DriverDiskStat{Name: strings.TrimSpace(d.Set), Position: d.Slot}
	fillStat(&s.Main, d.Main)
	fillStat(&s.Sub, d.Sub)
	return s
}

func fillStat(dst any, values Stats) {
	v := reflect.ValueOf(dst).Elem()
	for i := 0; i < v.NumField(); i++ {
		key, _, _ := strings.Cut(v.Type().Field(i).Tag.Get("yaml"), ",")
		if value, ok := values[key]; ok {
			v.Field(i).SetFloat(value)
		}
	}
}

func (a Agent) validate() error {
	if a.Potential != nil && (*a.Potential < 0 || *a.Potential > 6) {
		return fmt.Errorf("潜能影像须在 0 至 6 之间")
	}
	if strings.TrimSpace(a.Name) == "" || len(a.Name) > 150 || a.Rank < 0 || a.Rank > 6 || a.Level < 0 || a.Level > 60 || a.EngineRank < 0 || a.EngineRank > 5 {
		return fmt.Errorf("代理人名字、等级、影画或音擎星级无效")
	}
	if a.Promotion != nil {
		if _, err := models.TrainingStage(a.Level, a.Promotion); err != nil {
			return err
		}
	}
	if a.EnginePromotion != nil {
		if _, err := models.EngineTrainingStage(a.EngineLevel, a.EnginePromotion); err != nil {
			return err
		}
	}
	if a.EngineLevel < 0 || a.EngineLevel > 60 {
		return fmt.Errorf("音擎等级须在 1 至 60 之间")
	}
	if a.Base != nil {
		if a.Specialty == models.SpecialtyArmorer {
			if a.Base.Defense <= 0 || a.Base.SharpCritDamage <= 0 {
				return fmt.Errorf("锋御自定义基础面板需要正的防御力和锐暴伤害")
			}
		} else if a.Base.Attack <= 0 {
			return fmt.Errorf("自定义基础面板需要正的攻击力")
		}
	}
	return nil
}
