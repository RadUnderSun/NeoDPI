//go:build windows

package systemproxy

import (
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func (m *Manager) setWindows(pacURL string) {
	key, err := registry.OpenKey(registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Internet Settings`,
		registry.ALL_ACCESS)
	if err != nil {
		return
	}
	defer key.Close()

	if pacURL != "" {
		key.SetStringValue("AutoConfigURL", pacURL)
		key.SetDWordValue("ProxyEnable", 0)
	} else {
		key.DeleteValue("AutoConfigURL")
	}

	wininet := windows.NewLazySystemDLL("wininet.dll")
	internetSetOption := wininet.NewProc("InternetSetOptionW")
	internetSetOption.Call(0, 39, 0, 0)
	internetSetOption.Call(0, 37, 0, 0)
}

func (m *Manager) setLinux(pacURL string) {}