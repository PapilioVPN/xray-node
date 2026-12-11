package reload

import (
	"slices"
	"testing"
)

func TestPlanKeepsNativeOrder(t *testing.T) {
	before := `{"outbounds":[{"tag":"direct","protocol":"freedom"},{"tag":"old","protocol":"blackhole"}]}`
	after := `{"outbounds":[{"tag":"direct","protocol":"freedom"},{"tag":"deny","protocol":"blackhole"}],"routing":{"rules":[{"type":"field","outboundTag":"deny","inboundTag":["in"]}]}}`
	plan, ok := Plan(before, after)
	if !ok || !plan.router ||
		!slices.Equal(plan.beforeRules, []outboundStep{{tag: "deny"}}) ||
		!slices.Equal(plan.afterRules, []outboundStep{{tag: "old", remove: true}}) {
		t.Fatalf("plan %+v, accepted %v", plan, ok)
	}
}

func TestPlanRequiresRestartForInboundChanges(t *testing.T) {
	before := `{"inbounds":[{"tag":"old"}],"outbounds":[{"tag":"direct","protocol":"freedom"}]}`
	after := `{"inbounds":[{"tag":"new"}],"outbounds":[{"tag":"direct","protocol":"freedom"}]}`
	if _, ok := Plan(before, after); ok {
		t.Fatal("inbound change was accepted for live update")
	}
}

func TestPlanKeepsEffectiveObserverCurrent(t *testing.T) {
	const defaultObserver = `"api":{"services":["ObservatoryService"]}`
	const explicitObserver = `"observatory":{"subjectSelector":["watch"]}`
	makeConfig := func(observer, tag, protocol string) string {
		return `{` + observer + `,"outbounds":[{"tag":"watch","protocol":"` + protocol +
			`"},{"tag":"` + tag + `","protocol":"freedom"}]}`
	}
	if _, ok := Plan(makeConfig(defaultObserver, "old", "freedom"), makeConfig(defaultObserver, "new", "freedom")); ok {
		t.Fatal("auto-selected tags would become stale in a live update")
	}
	if _, ok := Plan(makeConfig(explicitObserver, "old", "freedom"), makeConfig(explicitObserver, "new", "freedom")); !ok {
		t.Fatal("changing an unobserved outbound does not require restarting")
	}
	if _, ok := Plan(makeConfig(explicitObserver, "old", "freedom"), makeConfig(explicitObserver, "old", "blackhole")); ok {
		t.Fatal("filtering an explicit selector changes the native observer")
	}
}
