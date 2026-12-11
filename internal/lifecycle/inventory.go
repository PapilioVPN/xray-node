package lifecycle

import "github.com/PapilioVPN/xray-node/internal/inventory"

func (m *Manager) InventoryTarget() (inventory.Target, bool) {
	p := m.snapshot()
	if p == nil || p.Exited() || p.Stopping() {
		return inventory.Target{}, false
	}
	return p.InventoryTarget(), true
}
