package menu

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/AlecAivazis/survey/v2"

	"neodpi/internal/appctx"
	"neodpi/internal/fileutils"
	"neodpi/internal/runnerservice"
	"neodpi/internal/tester"
	"neodpi/internal/testreport"
	"neodpi/internal/ui"
)

func TestMenu(ctx *appctx.AppContext) {
	strategies := selectStrategies()
	if len(strategies) == 0 {
		return
	}
	targets := selectDomains()
	if len(targets) == 0 {
		return
	}

	wasRunning := ctx.Runner.IsRunning()
	if wasRunning {
		ctx.Runner.Stop()
	}
	runTests(ctx, strategies, targets)
	if wasRunning {
		runnerservice.StartRunner(ctx.Runner, ctx.Config)
	}
	ui.Pause()
}

func selectStrategies() []string {
	dir := fileutils.GetStrategiesDir()
	os.MkdirAll(dir, 0755)

	pattern := filepath.Join(dir, "*.txt")
	files, _ := filepath.Glob(pattern)
	sort.Strings(files)

	type fileEntry struct {
		name       string
		strategies []string
	}
	var entries []fileEntry
	var options []string

	for _, path := range files {
		strats := fileutils.LoadStrategies(path)
		if len(strats) == 0 {
			continue
		}
		name := filepath.Base(path)
		label := fmt.Sprintf("%s (%d strategies)", name, len(strats))
		entries = append(entries, fileEntry{name: name, strategies: strats})
		options = append(options, label)
	}

	if len(options) == 0 {
		ui.Warn("No non-empty .txt files found in 'strategies' folder.")
		ui.Pause()
		return nil
	}

	var selected []string
	prompt := &survey.MultiSelect{
		Message: "1. Select strategy files (Space to select, Enter to confirm):",
		Options: options,
		Default: options[:1],
	}
	if err := survey.AskOne(prompt, &selected); err != nil {
		return nil
	}
	if len(selected) == 0 {
		ui.Warn("Nothing selected.")
		ui.Pause()
		return nil
	}

	selectedSet := make(map[string]struct{}, len(selected))
	for _, s := range selected {
		selectedSet[s] = struct{}{}
	}

	var result []string
	seen := make(map[string]struct{})
	for _, entry := range entries {
		label := fmt.Sprintf("%s (%d strategies)", entry.name, len(entry.strategies))
		if _, ok := selectedSet[label]; !ok {
			continue
		}
		for _, s := range entry.strategies {
			if _, exists := seen[s]; !exists {
				seen[s] = struct{}{}
				result = append(result, s)
			}
		}
	}
	return result
}

func selectDomains() []string {
	domainLists := fileutils.GetAvailableDomainLists()
	if len(domainLists) == 0 {
		ui.Warn("No .txt files found in 'domains' folder.")
		ui.Pause()
		return nil
	}

	names := make([]string, 0, len(domainLists))
	for name := range domainLists {
		names = append(names, name)
	}
	sort.Strings(names)

	var options []string
	for _, name := range names {
		domains := domainLists[name]
		options = append(options, fmt.Sprintf("%s (%d domains)", name, len(domains)))
	}

	var selected []string
	prompt := &survey.MultiSelect{
		Message: "2. Select domain lists to test (Space to select, Enter to confirm):",
		Options: options,
		Default: options,
	}
	if err := survey.AskOne(prompt, &selected); err != nil {
		return nil
	}
	if len(selected) == 0 {
		ui.Warn("Nothing selected.")
		ui.Pause()
		return nil
	}

	selectedSet := make(map[string]struct{}, len(selected))
	for _, s := range selected {
		selectedSet[s] = struct{}{}
	}

	var result []string
	seen := make(map[string]struct{})
	for _, name := range names {
		domains := domainLists[name]
		label := fmt.Sprintf("%s (%d domains)", name, len(domains))
		if _, ok := selectedSet[label]; !ok {
			continue
		}
		for _, d := range domains {
			if _, exists := seen[d]; !exists {
				seen[d] = struct{}{}
				result = append(result, d)
			}
		}
	}
	return result
}

func runTests(ctx *appctx.AppContext, strategies, targets []string) {
	fmt.Printf("Checking direct access for %d domains...\n", len(targets))
	directOK, blocked := tester.CheckDirectAccess(
		targets,
		ctx.Config.Timeout,
		ctx.Config.Concurrency,
	)
	fmt.Printf("Direct OK: %s | Need bypass: %s\n\n",
		ui.GreenText(fmt.Sprintf("%d", len(directOK))),
		ui.RedText(fmt.Sprintf("%d", len(blocked))))

	if len(blocked) == 0 {
		ui.Success("All targets are accessible directly.")
		return
	}

	blockedSet := make(map[string]struct{}, len(blocked))
	for _, b := range blocked {
		blockedSet[b] = struct{}{}
	}

	var blockedRules []string
	for _, rule := range targets {
		expanded := runnerservice.ExpandRawDomains([]string{rule})
		for _, t := range expanded {
			if _, ok := blockedSet[t]; ok {
				blockedRules = append(blockedRules, rule)
				break
			}
		}
	}

	ranked := tester.TestStrategiesSync(
		strategies,
		blockedRules,
		10809,
		ctx.Config.Timeout,
		ctx.Config.Concurrency,
		minInt(3, len(strategies)),
		ctx.Runner.BinaryPath,
		testreport.PrintProgress,
	)

	strategyMap := tester.AssignBestStrategies(ranked)
	if len(strategyMap) > 0 {
		testreport.PrintResults(strategyMap, len(blocked))
		var apply bool
		prompt := &survey.Confirm{
			Message: "Save and apply per-domain routing?",
		}
		survey.AskOne(prompt, &apply)
		if apply {
			applyResults(ctx, strategyMap, ranked)
		}
	} else {
		fmt.Println()
		ui.Error("No working strategy found.")
	}
}

func applyResults(ctx *appctx.AppContext, strategyMap map[string][]string, ranked []tester.StrategyResult) {
	for strategy, domains := range strategyMap {
		for _, domain := range domains {
			ctx.Config.DomainStrategies[domain] = strategy
		}
	}
	if len(ranked) > 0 {
		ctx.Config.Strategy = ranked[0].Strategy
	}
	ctx.Save()
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func init() {
	_ = strings.TrimSpace
}