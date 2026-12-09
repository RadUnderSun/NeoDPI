//go:build linux

package systemproxy

import (
	"os/exec"
)

func (m *Manager) setLinux(pacURL string) {
	if path, err := exec.LookPath("gsettings"); err == nil {
		if pacURL != "" {
			exec.Command(path, "set", "org.gnome.system.proxy", "mode", "auto").Run()
			exec.Command(path, "set", "org.gnome.system.proxy", "autoconfig-url", pacURL).Run()
		} else {
			exec.Command(path, "set", "org.gnome.system.proxy", "mode", "none").Run()
			exec.Command(path, "reset", "org.gnome.system.proxy", "autoconfig-url").Run()
		}
	}

	kwrite := ""
	if p, err := exec.LookPath("kwriteconfig6"); err == nil {
		kwrite = p
	} else if p, err := exec.LookPath("kwriteconfig5"); err == nil {
		kwrite = p
	}
	if kwrite != "" {
		if pacURL != "" {
			exec.Command(kwrite, "--file", "kioslaverc", "--group", "Proxy Settings", "--key", "ProxyType", "2").Run()
			exec.Command(kwrite, "--file", "kioslaverc", "--group", "Proxy Settings", "--key", "Proxy Config Script", pacURL).Run()
		} else {
			exec.Command(kwrite, "--file", "kioslaverc", "--group", "Proxy Settings", "--key", "ProxyType", "0").Run()
		}
		if dbusSend, err := exec.LookPath("dbus-send"); err == nil {
			exec.Command(dbusSend, "--type=signal", "/KIO/Scheduler",
				"org.kde.KIO.Scheduler.reparseSlaveConfiguration", "string:").Run()
		}
	}
}
func (m *Manager) setWindows(pacURL string) {}
