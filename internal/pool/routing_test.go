package pool

import (
	"testing"
	"time"
)

func TestGroupRank(t *testing.T) {
	g := routeGroups{}
	now := time.Now()
	lines := []Candidate{{KeyID: "paid", Billing: &BillingFunding{Mode: "subscription"}}, {KeyID: "gui", Model: "gui-plus"}, {KeyID: "a"}, {KeyID: "b", EgressMode: "via-governance"}}
	counts := map[string]int{}
	for i := 0; i < 12; i++ {
		result, _ := g.rank("p", "global-en-script", "", lines, now)
		counts[result[0].KeyID]++
	}
	if counts["b"] != 8 || counts["a"] != 4 {
		t.Fatal(counts)
	}
	if r, broken := g.rank("p", "global-en-script", "a", lines, now); broken || r[0].KeyID != "a" {
		t.Fatal("pin")
	}
	if _, broken := g.rank("p", "global-en-script", "a", lines[:2], now); !broken {
		t.Fatal("broken pin")
	}
}
