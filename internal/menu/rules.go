package menu

import (
	"fmt"

	"github.com/AlecAivazis/survey/v2"

	"neodpi/internal/appctx"
	"neodpi/internal/ui"
)

func RulesMenu(ctx *appctx.AppContext) {
	for {
		ui.ClearScreen()
		state := "ON"
		if !ctx.Config.SplitTunneling {
			state = "OFF"
		}

		options := []string{
			"Toggle split tunneling",
			"⚠️  Clear per-domain strategies",
			"Back",
		}

		var selected string
		prompt := &survey.Select{
			Message: fmt.Sprintf("Rules (Split tunneling: %s):", state),
			Options: options,
		}
		if err := survey.AskOne(prompt, &selected); err != nil {
			return
		}

		switch selected {
		case "Toggle split tunneling":
			ctx.Config.SplitTunneling = !ctx.Config.SplitTunneling
			ctx.Save()
		case "⚠️  Clear per-domain strategies":
			ctx.Config.DomainStrategies = make(map[string]string)
			ctx.Save()
			ui.Success("Per-domain strategies cleared. Using single fallback strategy.")
			ui.Pause()
		default:
			return
		}
	}
}