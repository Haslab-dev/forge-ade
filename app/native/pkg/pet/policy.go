package pet

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"time"
)

// Rule is one clip and when it plays, matching nsgo-pet / Big Blue Fish's
// animations.json format.
type Rule struct {
	ID             string   `json:"Id"`
	File           string   `json:"File"`
	Pool           string   `json:"Pool"`
	Weight         float64  `json:"Weight"`
	NightOnly      bool     `json:"NightOnly"`
	SeasonOnly     string   `json:"SeasonOnly"`
	SummerWeight   *float64 `json:"SummerWeight"`
	WinterWeight   *float64 `json:"WinterWeight"`
	MorningWeight  *float64 `json:"MorningWeight"`
	Meal           string   `json:"Meal"`
	MealBoost      float64  `json:"MealBoost"`
	Festival       string   `json:"Festival"`
	RadiusDays     float64  `json:"RadiusDays"`
	FestivalMode   string   `json:"FestivalMode"`
	FestivalWeight float64  `json:"FestivalWeight"`
	WorkKind       string   `json:"WorkKind"`
	WorkWeight     float64  `json:"WorkWeight"`
	MoveKind       string   `json:"MoveKind"`
	HourParity     int      `json:"HourParity"`
}

// Context is what clip weights depend on besides the rules: local time and
// what the user is currently doing in ForgeADE.
type Context struct {
	Now       time.Time
	Coding    bool
	Working   bool
	Dizzy     bool
	Exhausted bool
}

// Policy chooses a pet's clips by pool and weight.
type Policy struct {
	Rules []Rule
	byID  map[string]Rule
}

// NewPolicy parses a pet's animations.json.
func NewPolicy(data []byte) (*Policy, error) {
	var rules []Rule
	if err := json.Unmarshal(data, &rules); err != nil {
		return nil, fmt.Errorf("animations.json: %w", err)
	}
	p := &Policy{Rules: rules, byID: make(map[string]Rule, len(rules))}
	for _, r := range rules {
		if _, dup := p.byID[r.ID]; dup {
			return nil, fmt.Errorf("animations.json: duplicate rule %q", r.ID)
		}
		p.byID[r.ID] = r
	}
	return p, nil
}

// Find returns the rule named id, or the zero Rule when absent.
func (p *Policy) Find(id string) Rule {
	if p == nil {
		return Rule{}
	}
	return p.byID[id]
}

// Season returns the meteorological season of t's month.
func Season(t time.Time) string {
	switch m := t.Month(); {
	case m >= 3 && m <= 5:
		return "Spring"
	case m >= 6 && m <= 8:
		return "Summer"
	case m >= 9 && m <= 11:
		return "Autumn"
	}
	return "Winter"
}

const (
	breakfastHour = 8
	lunchHour     = 12
	dinnerHour    = 18
)

func nearHour(t time.Time, hour int) bool {
	minutes := math.Abs(float64(t.Hour()*60+t.Minute()) + float64(t.Second())/60 - float64(hour*60))
	return math.Min(minutes, 1440-minutes) <= 60
}

func atMeal(r Rule, t time.Time) bool {
	switch r.Meal {
	case "Breakfast":
		return nearHour(t, breakfastHour)
	case "Lunch":
		return nearHour(t, lunchHour)
	case "Dinner":
		return nearHour(t, dinnerHour)
	case "Any":
		return nearHour(t, breakfastHour) || nearHour(t, lunchHour) || nearHour(t, dinnerHour)
	}
	return false
}

// Weight returns the selection weight of r in pool at c (0 when ineligible).
func (p *Policy) Weight(r Rule, c Context) float64 {
	t := c.Now
	if t.IsZero() {
		t = time.Now()
	}
	season := Season(t)
	if r.Pool == "Disabled" || (r.NightOnly && !c.Exhausted && t.Hour() >= 8 && t.Hour() < 23) ||
		(r.SeasonOnly != "" && r.SeasonOnly != season) {
		return 0
	}
	w := r.Weight
	if season == "Summer" && r.SummerWeight != nil {
		w = *r.SummerWeight
	}
	if season == "Winter" && r.WinterWeight != nil {
		w = *r.WinterWeight
	}
	if t.Hour() >= 6 && t.Hour() < 12 && r.MorningWeight != nil {
		w = *r.MorningWeight
	}
	if atMeal(r, t) {
		w += r.MealBoost
	}
	switch r.WorkKind {
	case "Coding":
		if c.Coding {
			w += r.WorkWeight
		}
	case "Working":
		if c.Working {
			w += r.WorkWeight
		}
	case "Dizzy":
		if c.Dizzy {
			w += r.WorkWeight
		}
	case "Exhausted":
		if c.Exhausted {
			w += r.WorkWeight
		}
	}
	// Built-in fallback boosts for existing nsgo-pet packs (e.g. nsgo-chan)
	// that use bonk/sulk/hmph/idle-sleep IDs.
	if c.Dizzy && (r.ID == "bonk" || r.ID == "dizzy") {
		w += 1200
	}
	if c.Exhausted && (r.ID == "sulk" || r.ID == "hmph" || r.ID == "idle-sleep" || r.ID == "exhausted") {
		w += 1000
	}
	return math.Max(0, w)
}

// Pick chooses a weighted random rule from pool for c.
func (p *Policy) Pick(pool string, c Context, rnd *rand.Rand) (Rule, bool) {
	if p == nil {
		return Rule{}, false
	}
	var candidates []Rule
	var weights []float64
	total := 0.0
	for _, r := range p.Rules {
		if r.Pool != pool {
			continue
		}
		w := p.Weight(r, c)
		if w <= 0 {
			continue
		}
		candidates = append(candidates, r)
		weights = append(weights, w)
		total += w
	}
	if len(candidates) == 0 || total <= 0 {
		return Rule{}, false
	}
	if rnd == nil {
		return candidates[0], true
	}
	target := rnd.Float64() * total
	acc := 0.0
	for i, w := range weights {
		acc += w
		if target < acc {
			return candidates[i], true
		}
	}
	return candidates[len(candidates)-1], true
}
