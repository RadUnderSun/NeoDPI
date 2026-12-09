package systemproxy

import "runtime"

type Manager struct {
	active bool
}

func NewManager() *Manager {
	return &Manager{}
}

func (m *Manager) Enable(pacURL string) {
	switch runtime.GOOS {
	case "windows":
		m.setWindows(pacURL)
	case "linux":
		m.setLinux(pacURL)
	default:
		return
	}
	m.active = true
}

func (m *Manager) Disable() {
	if !m.active {
		return
	}
	switch runtime.GOOS {
	case "windows":
		m.setWindows("")
	case "linux":
		m.setLinux("")
	}
	m.active = false
}