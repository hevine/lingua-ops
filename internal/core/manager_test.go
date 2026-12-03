package core

import (
	"testing"

	"github.com/pcxx/lingua-ops/internal/domain"
)

func TestLifecycleOrderRespectsDependencies(t *testing.T) {
	svcs := []domain.Service{
		{ID: "api", Tier: 2, DependsOn: []string{"asr"}},
		{ID: "asr", Tier: 3},
		{ID: "tts", Tier: 3},
	}
	order, err := lifecycleOrder(svcs)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	pos := map[string]int{}
	for i, id := range order {
		pos[id] = i
	}
	if pos["asr"] > pos["api"] {
		t.Fatalf("dependency asr must come before api, got %v", order)
	}
	if len(order) != 3 {
		t.Fatalf("expected all services in order, got %v", order)
	}
}

func TestLifecycleOrderDetectsCycle(t *testing.T) {
	svcs := []domain.Service{
		{ID: "a", DependsOn: []string{"b"}},
		{ID: "b", DependsOn: []string{"a"}},
	}
	if _, err := lifecycleOrder(svcs); err == nil {
		t.Fatal("expected dependency_cycle error")
	}
}

func TestLifecycleOrderRejectsUnknownDependency(t *testing.T) {
	svcs := []domain.Service{
		{ID: "api", DependsOn: []string{"ghost"}},
	}
	if _, err := lifecycleOrder(svcs); err == nil {
		t.Fatal("expected unknown_dependency error")
	}
}
