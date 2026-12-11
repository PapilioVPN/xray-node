package accounts

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
)

func BenchmarkLiveAssignmentPlan(b *testing.B) {
	const usersCount, inboundsCount = 16_384, 128
	inbounds := make([]InboundAccounts, inboundsCount)
	for i := range inbounds {
		inbounds[i].Inbound = Inbound{Tag: fmt.Sprintf("in-%03d", i), Protocol: "vless"}
	}
	roster, err := NewRoster(inbounds)
	if err != nil {
		b.Fatal(err)
	}
	users := make([]User, usersCount)
	const id = "48db2773-f77c-4da9-be96-c9cd3a46cc10"
	for i := range users {
		first, second := inbounds[i%inboundsCount].Inbound.Tag, inbounds[(i+7)%inboundsCount].Inbound.Tag
		users[i] = User{Email: fmt.Sprintf("user-%d@example.test", i), Inbounds: []string{first, second}, Proxies: Proxies{VLESS: &VLESS{ID: id}}}
		in := roster.byTag[first]
		roster.store(in, record{entry: entry{Email: users[i].Email, ID: "2c18bef1-8774-4eb6-a10c-e776a436e202"}})
	}
	// The scan and index produce the same ordered native change plans. The
	// comparison measures planning and equality, not network or actual application.
	scan := func() []*liveUpdate {
		plan := make([]*liveUpdate, 0, len(inbounds))
		for _, spec := range inbounds {
			in := roster.byTag[spec.Inbound.Tag]
			update := &liveUpdate{in: in}
			for _, user := range users {
				current, exists := in.entries[in.key(user.Email)]
				if slices.Contains(user.Inbounds, in.Tag) {
					if next, ok := resolve(in.Inbound, user); ok {
						if !exists || !current.entry.equal(next) {
							update.add = append(update.add, next)
						}
						continue
					}
				}
				if exists {
					update.remove = append(update.remove, user.Email)
				}
			}
			slices.Sort(update.remove)
			if len(update.add) != 0 || len(update.remove) != 0 {
				plan = append(plan, update)
			}
		}
		return plan
	}
	index := func() []*liveUpdate {
		p, err := roster.plan(users, false)
		if err != nil {
			b.Fatal(err)
		}
		return p
	}
	if !reflect.DeepEqual(scan(), index()) {
		b.Fatal("reference-shaped scan and index disagree")
	}
	for name, plan := range map[string]func() []*liveUpdate{"scan": scan, "index": index} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_ = plan()
			}
		})
	}
}
