package lab

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"zzz_helper/modules/zzz/models"
)

type SetDescription struct {
	Name string `json:"name"`
	Two  string `json:"two"`
	Four string `json:"four"`
}

func (c *Catalog) unconfiguredFour(name string) bool {
	if c.SetDescriptions[name].Four == "" {
		return false
	}
	d, _ := c.Sets.GetInfo(name)
	return !modeledTier(d, 4)
}

func modeledTier(rule models.DriverSetAttribute, pieces int) bool {
	return pieces == 2 && rule.Piece2 != (models.CommonAttribute{}) ||
		pieces == 4 && (rule.Piece4 != (models.CommonAttribute{}) || rule.FourTrigger != nil || len(rule.AdditionalTriggers) > 0 || len(rule.PanelBonuses) > 0) ||
		slices.ContainsFunc(rule.Daze, func(b models.ScopedBonus) bool { return b.Pieces == pieces }) ||
		slices.ContainsFunc(rule.Scoped, func(b models.ScopedBonus) bool { return b.Pieces == pieces })
}

// Accept a single unconditional stat only. Conditional prose needs a configured rule.
var simpleBonus = regexp.MustCompile(`^(.+?)(?:提升|提高|增加|\+)\s*([0-9]+(?:\.[0-9]+)?)\s*(%|％|点)?[。.]?$`)

func twoPieceStat(text string) (models.AgentAttribute, bool) {
	attr := models.AgentAttribute{}
	parts := simpleBonus.FindStringSubmatch(strings.TrimSpace(text))
	if parts == nil {
		return attr, false
	}
	percent := parts[3] == "%" || parts[3] == "％"
	value, err := strconv.ParseFloat(parts[2], 64)
	if err != nil || value <= 0 {
		return attr, false
	}
	name := strings.TrimSpace(parts[1])
	// Normalize ordinary record spellings before matching UI stat labels.
	name = strings.TrimSuffix(name, "加成")
	for _, d := range StatDefs {
		if d.Percent != percent || (strings.TrimSuffix(d.Label, "加成") != name && strings.ReplaceAll(strings.TrimSuffix(d.Label, "加成"), "属性", "") != name) {
			continue
		}
		key := d.Key
		if key == "energy_regen" || key == "impact" {
			key += "_bonus"
		}
		if percent {
			value /= 100
		}
		fillStat(&attr, Stats{key: value})
		return attr, true
	}
	return attr, false
}

// A saved rule overrides only the supplied parts of a set's catalog entry.
type SetRule struct {
	Set      string                 `json:"set"`
	TwoPiece *models.AgentAttribute `json:"twoPiece,omitempty"`
	Scoped   []models.ScopedBonus   `json:"scoped"`
	Reason   string                 `json:"reason"`
	Source   string                 `json:"source,omitempty"`
	Updated  string                 `json:"updated,omitempty"`
}

func (s *Service) SaveRule(ctx context.Context, r SetRule) (SetRule, error) {
	r.Set = strings.TrimSpace(r.Set)
	if r.Set == "" || len(r.Set) > 150 || strings.TrimSpace(r.Reason) == "" || len(r.Scoped) > 20 {
		return r, fmt.Errorf("请填写套装名、效果及依据")
	}
	for _, e := range r.Scoped {
		if e.Pieces != 2 && e.Pieces != 4 || !(e.Bonus > 0 && e.Bonus <= 5) || len(e.Moves) == 0 {
			return r, fmt.Errorf("效果需要 2 或 4 件、正的增伤比例和适用招式")
		}
		seen := map[string]bool{}
		for _, m := range e.Moves {
			if !slices.Contains(Moves, m) || seen[m] {
				return r, fmt.Errorf("招式无效或重复")
			}
			seen[m] = true
		}
	}
	r.Updated = now()
	return r, s.Store.transaction(ctx, func(tx *sql.Tx) error { return putRecord(ctx, tx, "rule", r.Set+"|"+r.Source, r) })
}
func (s *Service) catalogFor(ctx context.Context, q queryer) (*Catalog, error) {
	rules, err := listRecords[SetRule](ctx, q, "rule")
	if err != nil {
		return nil, err
	}
	descriptions, err := listRecords[SetDescription](ctx, q, "set_description")
	if err != nil {
		return nil, err
	}
	if len(rules) == 0 && len(descriptions) == 0 {
		return s.Catalog, nil
	}
	c := *s.Catalog
	c.Sets = slices.Clone(c.Sets)
	c.SetDescriptions = map[string]SetDescription{}
	for _, desc := range descriptions {
		desc.Name = strings.TrimSpace(desc.Name)
		c.SetDescriptions[desc.Name] = desc
		if bonus, ok := twoPieceStat(desc.Two); ok {
			i := slices.IndexFunc(c.Sets, func(d models.DriverSetAttribute) bool { return d.Name == desc.Name })
			if i < 0 {
				c.Sets = append(c.Sets, models.DriverSetAttribute{Name: desc.Name})
				i = len(c.Sets) - 1
			}
			c.Sets[i].Piece2.OutGame = bonus
		}
	}
	for _, source := range []string{"agent", "user"} {
		for _, r := range rules {
			if r.Source != source {
				continue
			}
			i := slices.IndexFunc(c.Sets, func(d models.DriverSetAttribute) bool { return r.Set == d.Name })
			if i < 0 {
				c.Sets = append(c.Sets, models.DriverSetAttribute{Name: r.Set})
				i = len(c.Sets) - 1
			}
			c.Sets[i].Scoped = r.Scoped
			if r.TwoPiece != nil {
				c.Sets[i].Piece2.OutGame = *r.TwoPiece
			}
		}
	}
	return &c, nil
}
func (s *Service) EffectiveSets(ctx context.Context) (models.SDriversInfo, error) {
	c, e := s.catalogFor(ctx, s.Store.db)
	if e != nil {
		return nil, e
	}
	return c.Sets, nil
}

// Names confirmed by a roster or a reviewed screenshot can be recognized even
// before a damage rule has been entered for the set.
func knownSetNames(ctx context.Context, q queryer, catalog models.SDriversInfo) ([]string, error) {
	names := make([]string, 0, len(catalog))
	for _, d := range catalog {
		names = append(names, d.Name)
	}
	rows, err := q.QueryContext(ctx, "SELECT DISTINCT json_extract(body,'$.set') FROM lab_disc ORDER BY 1")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			return nil, err
		}
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names, rows.Err()
}
