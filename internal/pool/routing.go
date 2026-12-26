package pool

import (
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

var utilityOnly = regexp.MustCompile("(?i)gui-plus|intent-detect|xiaomi-analysis|hy-mt|seed-translation|kimi-.*-code")
var characterOnly = regexp.MustCompile("(?i)character|hy-role|hunyuan-role")

type groupState struct {
	scores map[string]int
	recent []string
}
type routeGroups struct {
	sync.Mutex
	byKey map[string]*groupState
}

// Rank only the already-authorized candidates. Never use client-provided
// preferences to add a line or to bypass the funding tier.
func (g *routeGroups) rank(project, group, pin string, lines []Candidate, now time.Time) ([]Candidate, bool) {
	g.Lock()
	defer g.Unlock()
	if g.byKey == nil {
		g.byKey = map[string]*groupState{}
	}
	key := project + "|" + group
	state := g.byKey[key]
	if state == nil {
		if len(g.byKey) >= 512 {
			clear(g.byKey)
		}
		state = &groupState{scores: map[string]int{}}
		g.byKey[key] = state
	}
	type option struct {
		c                   Candidate
		tier, weight, score int
	}
	choices := make([]option, 0, len(lines))
	for _, c := range lines {
		if utilityOnly.MatchString(c.Model) || characterOnly.MatchString(c.Model) && !strings.Contains(group, "script") {
			continue
		}
		tier, weight := 0, 10
		if c.Standby {
			tier += 2
		}
		if b := c.Billing; b != nil {
			if b.Mode == "subscription" {
				tier++
			}
			if b.PackExpiresAt != nil {
				d := b.PackExpiresAt.Sub(now)
				switch {
				case d <= 14*24*time.Hour:
					weight = 25
				case d <= 45*24*time.Hour:
					weight = 18
				default:
					weight = 12
				}
			}
		}
		if group == "global-en-script" && c.EgressMode == "via-governance" {
			weight *= 2
		}
		if group == "cn-market-insight" && c.EgressMode != "via-governance" {
			weight *= 2
		}
		if len(state.recent) == 20 {
			found := false
			for _, id := range state.recent {
				if id == c.KeyID {
					found = true
					break
				}
			}
			if !found {
				weight = weight * 3 / 2
			}
		}
		choices = append(choices, option{c, tier, weight, state.scores[c.KeyID] + weight})
	}
	if len(choices) == 0 {
		return nil, pin != ""
	}
	sort.SliceStable(choices, func(i, j int) bool {
		a, b := choices[i], choices[j]
		if a.tier != b.tier {
			return a.tier < b.tier
		}
		if a.c.KeyID == pin || b.c.KeyID == pin {
			return a.c.KeyID == pin && b.c.KeyID != pin
		}
		return a.score > b.score
	})
	top := choices[0]
	result := make([]Candidate, 0, len(choices))
	for _, o := range choices {
		result = append(result, o.c)
		if top.c.KeyID != pin && o.tier == top.tier {
			state.scores[o.c.KeyID] += o.weight
			state.scores[top.c.KeyID] -= o.weight
		}
	}
	state.recent = append(state.recent, top.c.KeyID)
	if len(state.recent) > 20 {
		state.recent = state.recent[1:]
	}
	return result, pin != "" && top.c.KeyID != pin
}
