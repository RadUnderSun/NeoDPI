package app

import (
	"fmt"
	"strings"

	"github.com/AlecAivazis/survey/v2"

	"path/filepath"
	"runtime"
	"neodpi/internal/appctx"
	"neodpi/internal/fileutils"
	"neodpi/internal/menu"
	"neodpi/internal/runner"
	"neodpi/internal/runnerservice"
	"neodpi/internal/ui"
)

var modes = map[string]string{
	"pac_auto":   "Enabled",
	"pac_manual": "Disabled",
}

func Run() {
	binName := "ciadpi-x86_64"
	if runtime.GOOS == "windows" {
		binName = "ciadpi.exe"
	}

	ctx := &appctx.AppContext{
		Config: fileutils.LoadConfig(),
		Runner: runner.NewRunner(filepath.Join("bin", binName)),
	}
	defer func() {
		if ctx.Runner.IsRunning() {
			ctx.Runner.Stop()
		}
	}()
	mainLoop(ctx)
}

func mainLoop(ctx *appctx.AppContext) {
	for {
		renderHeader(ctx)
		action := askAction(ctx)
		if action == "" || action == "exit" {
			return
		}
		switch action {
		case "power":
			togglePower(ctx)
		case "mode":
			toggleMode(ctx)
		case "http_proxy":
			toggleHTTP(ctx)
		case "import":
			menu.ImportSubscription()
		case "rules":
			menu.RulesMenu(ctx)
		case "test":
			menu.TestMenu(ctx)
		case "settings":
			menu.SettingsMenu(ctx)
		}
	}
}

func askAction(ctx *appctx.AppContext) string {
	modeKey := ctx.Config.Mode
	modeLabel := modes[modeKey]
	if modeLabel == "" {
		modeLabel = modes["pac_auto"]
	}
	httpLabel := "OFF"
	if ctx.Config.HTTPProxy {
		httpLabel = "ON"
	}
	powerLabel := "Start"
	if ctx.Runner.IsRunning() {
		powerLabel = "Stop"
	}

	options := []string{
		powerLabel,
		"─────────── Routing & Proxy ───────────",
		fmt.Sprintf("System Proxy: %s", modeLabel),
		fmt.Sprintf("HTTP Gateway: %s", httpLabel),
		"─────────── Configuration ───────────",
		"Import subscription (VLESS, Hy2, SS, etc.)",
		"Rules",
		"Strategy Test",
		"Settings",
		"────────────────────────────────────────",
		"Exit",
	}

	var selected string
	prompt := &survey.Select{
		Message: "Menu:",
		Options: options,
	}
	if err := survey.AskOne(prompt, &selected); err != nil {
		return "exit"
	}

	switch {
	case selected == powerLabel:
		return "power"
	case selected == fmt.Sprintf("System Proxy: %s", modeLabel):
		return "mode"
	case selected == fmt.Sprintf("HTTP Gateway: %s", httpLabel):
		return "http_proxy"
	case selected == "Import subscription (VLESS, Hy2, SS, etc.)":
		return "import"
	case selected == "Rules":
		return "rules"
	case selected == "Strategy Test":
		return "test"
	case selected == "Settings":
		return "settings"
	default:
		return "exit"
	}
}

func toggleMode(ctx *appctx.AppContext) {
	if ctx.Config.Mode == "pac_auto" {
		ctx.Config.Mode = "pac_manual"
	} else {
		ctx.Config.Mode = "pac_auto"
	}
	ctx.Save()
	restartIfRunning(ctx)
}

func toggleHTTP(ctx *appctx.AppContext) {
	ctx.Config.HTTPProxy = !ctx.Config.HTTPProxy
	ctx.Save()
	restartIfRunning(ctx)
}

func restartIfRunning(ctx *appctx.AppContext) {
	if !ctx.Runner.IsRunning() {
		return
	}
	ctx.Runner.Stop()
	if err := startRunnerSafe(ctx); err != nil {
		ui.Error(fmt.Sprintf("Error: %v", err))
		ui.Pause()
	}
}

func togglePower(ctx *appctx.AppContext) {
	if ctx.Runner.IsRunning() {
		ctx.Runner.Stop()
		return
	}
	if err := startRunnerSafe(ctx); err != nil {
		ui.Error(fmt.Sprintf("Error: %v", err))
		ui.Pause()
	}
}

func startRunnerSafe(ctx *appctx.AppContext) error {
	runnerservice.StartRunner(ctx.Runner, ctx.Config)
	return nil
}

func renderHeader(ctx *appctx.AppContext) {
	ui.ClearScreen()
	status := statusLabel(ctx.Runner)
	profile := profileLabel(ctx.Config)
	split := splitLabel(ctx.Config)
	fmt.Printf("NeoDPI | Status: %s\n", status)
	fmt.Printf("Profile: %s | Split: %s\n\n", profile, ui.CyanText(split))
}

func statusLabel(r *runner.Runner) string {
	if !r.IsRunning() {
		return ui.RedText("STOPPED")
	}
	parts := []string{fmt.Sprintf("%d proc", r.ProcessCount())}
	if r.PacURL != "" {
		parts = append(parts, fmt.Sprintf("PAC: %s", r.PacURL))
	}
	if r.HTTPProxyURL != "" {
		parts = append(parts, fmt.Sprintf("HTTP: %s", r.HTTPProxyURL))
	}
	return ui.GreenText(fmt.Sprintf("RUNNING (%s)", strings.Join(parts, " | ")))
}

func profileLabel(config *fileutils.Config) string {
	strategyMap := runnerservice.BuildStrategyMap(config)
	if len(strategyMap) == 0 {
		return ui.YellowText(config.Strategy)
	}
	mapped := 0
	for _, domains := range strategyMap {
		mapped += len(domains)
	}
	return ui.YellowText(fmt.Sprintf("%d strategies (%d domains)", len(strategyMap), mapped))
}

func splitLabel(config *fileutils.Config) string {
	if config.SplitTunneling {
		return fmt.Sprintf("ON (%d domains)", len(fileutils.GetAllDomains()))
	}
	return "OFF (All traffic)"
}