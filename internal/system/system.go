package system

import (
	"fmt"
	"os/exec"
	"runtime"

	"neodpi/internal/ui"
)

func OpenFolder(folder string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer", folder)
	case "darwin":
		cmd = exec.Command("open", folder)
	default:
		cmd = exec.Command("xdg-open", folder)
	}
	if err := cmd.Start(); err != nil {
		fmt.Printf("%s (%s)\n", ui.YellowText("Folder path: "+folder), ui.RedText(err.Error()))
		ui.Pause()
	}
}