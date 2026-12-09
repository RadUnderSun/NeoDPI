package testreport

import (
	"fmt"
	"os"
	"strings"

	"github.com/olekukonko/tablewriter"

	"neodpi/internal/tester"
	"neodpi/internal/ui"
)

func PrintProgress(idx, total int, res tester.StrategyResult) {
	strategy := ui.Truncate(res.Strategy, 50)
	fmt.Printf("  [%02d/%02d] %-50s -> %s\n", idx, total, strategy, badge(res))
}

func PrintResults(strategyMap map[string][]string, total int) {
	revived := 0
	for _, domains := range strategyMap {
		revived += len(domains)
	}

	fmt.Println()
	table := tablewriter.NewWriter(os.Stdout)
	table.SetHeader([]string{"Domain", "Strategy"})
	table.SetCaption(true, fmt.Sprintf("Revived %d/%d domains", revived, total))
	table.SetBorder(true)
	table.SetColumnSeparator("│")
	table.SetRowLine(false)

	for strategy, domains := range strategyMap {
		for _, domain := range domains {
			table.Append([]string{domain, ui.Truncate(strategy, 55)})
		}
	}
	table.Render()
}

func badge(res tester.StrategyResult) string {
	if res.Passed > 0 {
		var ratio string
		if res.Passed == res.Total {
			ratio = ui.BoldGreen(fmt.Sprintf("%d/%d", res.Passed, res.Total))
		} else {
			ratio = ui.BoldYellow(fmt.Sprintf("%d/%d", res.Passed, res.Total))
		}
		latency := latencyColor(res.AvgLatencyMs)
		return fmt.Sprintf("%s %s%s", ratio, latency, ui.Dim("ms"))
	}
	reason := failureReason(res.SampleError)
	return fmt.Sprintf("%s %s%s%s", ui.BoldRed(fmt.Sprintf("0/%d", res.Total)), ui.Dim("("), reason, ui.Dim(")"))
}

func latencyColor(latencyMs float64) string {
	val := fmt.Sprintf("%.0f", latencyMs)
	if latencyMs < 600 {
		return ui.GreenText(val)
	}
	if latencyMs < 1500 {
		return ui.YellowText(val)
	}
	return ui.RedText(val)
}

func failureReason(sampleError string) string {
	raw := sampleError
	if raw == "" {
		raw = "fail"
	}
	if strings.Contains(raw, "timed out") {
		return ui.YellowText("Timeout")
	}
	if strings.Contains(raw, "Reset") || strings.Contains(strings.ToLower(raw), "empty reply") {
		return ui.RedText("Reset by DPI")
	}
	if strings.Contains(raw, "SSL") {
		return ui.Magenta("SSL Error")
	}
	parts := strings.SplitN(raw, ") ", 2)
	msg := parts[len(parts)-1]
	if len(msg) > 55 {
		msg = msg[:55]
	}
	return ui.RedText(msg)
}