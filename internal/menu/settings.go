package menu

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/AlecAivazis/survey/v2"

	"neodpi/internal/appctx"
	"neodpi/internal/fileutils"
	"neodpi/internal/system"
	"neodpi/internal/ui"
)

func SettingsMenu(ctx *appctx.AppContext) {
	for {
		ui.ClearScreen()
		action := askSettingsAction(ctx)
		switch action {
		case "port":
			editPort(ctx)
		case "timeout":
			editTimeout(ctx)
		case "concurrency":
			editConcurrency(ctx)
		case "strategy":
			editStrategy(ctx)
		case "open_domains":
			system.OpenFolder(fileutils.GetDomainsDir())
			return
		case "open_strategies":
			system.OpenFolder(fileutils.GetStrategiesDir())
			return
		default:
			return
		}
	}
}

func askSettingsAction(ctx *appctx.AppContext) string {
	cfg := ctx.Config
	options := []string{
		fmt.Sprintf("Port                  %d", cfg.Port),
		fmt.Sprintf("Timeout               %gs", cfg.Timeout),
		fmt.Sprintf("Concurrency           %d", cfg.Concurrency),
		fmt.Sprintf("Fallback Strategy     %s", cfg.Strategy),
		"📂  Open domains folder",
		"📂  Open strategies folder",
		"Back",
	}

	var selected string
	prompt := &survey.Select{
		Message: "Settings:",
		Options: options,
	}
	if err := survey.AskOne(prompt, &selected); err != nil {
		return "back"
	}

	switch {
	case strings.HasPrefix(selected, "Port"):
		return "port"
	case strings.HasPrefix(selected, "Timeout"):
		return "timeout"
	case strings.HasPrefix(selected, "Concurrency"):
		return "concurrency"
	case strings.HasPrefix(selected, "Fallback Strategy"):
		return "strategy"
	case strings.Contains(selected, "domains folder"):
		return "open_domains"
	case strings.Contains(selected, "strategies folder"):
		return "open_strategies"
	default:
		return "back"
	}
}

func editPort(ctx *appctx.AppContext) {
	value := askInt("Local base port:", ctx.Config.Port)
	if value >= 0 {
		ctx.Config.Port = value
		ctx.Save()
	}
}

func editTimeout(ctx *appctx.AppContext) {
	value := askFloat("Timeout (seconds):", ctx.Config.Timeout)
	if value >= 0 {
		ctx.Config.Timeout = value
		ctx.Save()
	}
}

func editConcurrency(ctx *appctx.AppContext) {
	value := askInt("Max parallel checks:", ctx.Config.Concurrency)
	if value >= 0 {
		ctx.Config.Concurrency = value
		ctx.Save()
	}
}

func editStrategy(ctx *appctx.AppContext) {
	var value string
	prompt := &survey.Input{
		Message: "Custom fallback strategy:",
		Default: ctx.Config.Strategy,
	}
	if err := survey.AskOne(prompt, &value); err != nil {
		return
	}
	ctx.Config.Strategy = strings.TrimSpace(value)
	ctx.Save()
}

func askInt(prompt string, current int) int {
	var raw string
	p := &survey.Input{
		Message: prompt,
		Default: strconv.Itoa(current),
	}
	if err := survey.AskOne(p, &raw); err != nil {
		return -1
	}
	raw = strings.TrimSpace(raw)
	val, err := strconv.Atoi(raw)
	if err != nil {
		return -1
	}
	return val
}

func askFloat(prompt string, current float64) float64 {
	var raw string
	p := &survey.Input{
		Message: prompt,
		Default: strconv.FormatFloat(current, 'f', -1, 64),
	}
	if err := survey.AskOne(p, &raw); err != nil {
		return -1
	}
	raw = strings.TrimSpace(raw)
	val, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return -1
	}
	return val
}