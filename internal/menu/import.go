package menu

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/AlecAivazis/survey/v2"

	"neodpi/internal/fileutils"
	"neodpi/internal/ui"
	"neodpi/internal/urlparser"
)

const defaultListName = "subscription.txt"

func ImportSubscription() {
	var raw string
	prompt := &survey.Input{Message: "Subscription URL or links:"}
	if err := survey.AskOne(prompt, &raw); err != nil || strings.TrimSpace(raw) == "" {
		return
	}

	fmt.Println("Parsing...")
	domains, err := urlparser.ExtractDomains(raw)
	if err != nil {
		ui.Error(fmt.Sprintf("Parse error: %v", err))
		ui.Pause()
		return
	}
	if len(domains) == 0 {
		ui.Warn("No domains found.")
		return
	}
	saveDomains(domains)
}

func saveDomains(domains []string) {
	var name string
	prompt := &survey.Input{
		Message: "Save to list file (e.g. sub.txt):",
		Default: defaultListName,
	}
	if err := survey.AskOne(prompt, &name); err != nil || strings.TrimSpace(name) == "" {
		return
	}

	filename := strings.TrimSpace(name)
	if !strings.HasSuffix(filename, ".txt") {
		filename += ".txt"
	}
	path := filepath.Join(fileutils.GetDomainsDir(), filename)

	existing := fileutils.LoadDomainFile(path)
	merged := uniqueSorted(append(existing, domains...))

	content := strings.Join(merged, "\n") + "\n"
	os.WriteFile(path, []byte(content), 0644)
	ui.Success(fmt.Sprintf("Saved %d domains to domains/%s", len(merged), filename))
}

func uniqueSorted(items []string) []string {
	seen := make(map[string]struct{}, len(items))
	var result []string
	for _, item := range items {
		if _, exists := seen[item]; !exists {
			seen[item] = struct{}{}
			result = append(result, item)
		}
	}
	sort.Strings(result)
	return result
}