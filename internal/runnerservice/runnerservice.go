package runnerservice

import (
	"log"
	"os"
	"path/filepath"
	"strings"

	"neodpi/internal/autohostlister"
	"neodpi/internal/fileutils"
	"neodpi/internal/runner"
)

func ExpandRawDomains(rawDomains []string) []string {
	var expanded []string
	seen := make(map[string]struct{})
	for _, line := range rawDomains {
		if idx := strings.Index(line, "#"); idx >= 0 {
			line = line[:idx]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if idx := strings.Index(line, "->"); idx >= 0 {
			targetsPart := line[idx+2:]
			for _, t := range strings.Split(targetsPart, ",") {
				t = strings.TrimSpace(t)
				if t != "" {
					if _, exists := seen[t]; !exists {
						seen[t] = struct{}{}
						expanded = append(expanded, t)
					}
				}
			}
		} else {
			if _, exists := seen[line]; !exists {
				seen[line] = struct{}{}
				expanded = append(expanded, line)
			}
		}
	}
	return expanded
}

func BuildStrategyMap(config *fileutils.Config) map[string][]string {
	activeSet := make(map[string]struct{})
	for _, d := range ExpandRawDomains(fileutils.GetAllDomains()) {
		activeSet[d] = struct{}{}
	}
	strategyMap := make(map[string][]string)
	for domain, strategy := range config.DomainStrategies {
		if _, active := activeSet[domain]; active && strategy != "" {
			strategyMap[strategy] = append(strategyMap[strategy], domain)
		}
	}
	return strategyMap
}

func appendToAutohostlistFile(domain string) {
	domainsDir := filepath.Join(fileutils.GetBaseDir(), "domains")
	os.MkdirAll(domainsDir, 0755)
	autoFile := filepath.Join(domainsDir, "autohostlist.txt")

	existing := make(map[string]struct{})
	data, err := os.ReadFile(autoFile)
	if err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line != "" {
				existing[line] = struct{}{}
			}
		}
	}
	if _, exists := existing[domain]; !exists {
		f, err := os.OpenFile(autoFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
		if err == nil {
			f.WriteString(domain + "\n")
			f.Close()
		}
	}
}

func setupAutohostlister(r *runner.Runner, config *fileutils.Config) {
	var allStrategies []string
	stratDir := fileutils.GetStrategiesDir()
	files, _ := filepath.Glob(filepath.Join(stratDir, "*.txt"))
	for _, path := range files {
		for _, s := range fileutils.LoadStrategies(path) {
			found := false
			for _, existing := range allStrategies {
				if existing == s {
					found = true
					break
				}
			}
			if !found {
				allStrategies = append(allStrategies, s)
			}
		}
	}

	onFound := func(strategy, domain string) {
		config.DomainStrategies[domain] = strategy
		fileutils.SaveConfig(config)
		appendToAutohostlistFile(domain)
	}

	r.Hostlister.OnTimeout = autohostlister.MakeAutoSolver(
		r.Hostlister,
		r.BinaryPath,
		allStrategies,
		onFound,
		r.AddDynamicRoute,
	)
}

func StartRunner(r *runner.Runner, config *fileutils.Config) {
	setupAutohostlister(r, config)
	autoSystemProxy := config.Mode == "pac_auto"
	withHTTP := config.HTTPProxy
	strategyMap := BuildStrategyMap(config)

	if len(strategyMap) > 0 {
		fallbackStrategy := ""
		if !config.SplitTunneling {
			fallbackStrategy = config.Strategy
		}
		err := r.StartMulti(strategyMap, "127.0.0.1", config.Port, config.HTTPPort, fallbackStrategy, autoSystemProxy, withHTTP)
		if err != nil {
			log.Printf("StartMulti error: %v", err)
		}
		return
	}

	var hosts []string
	if config.SplitTunneling {
		hosts = ExpandRawDomains(fileutils.GetAllDomains())
	}
	err := r.Start("127.0.0.1", config.Port, config.HTTPPort, config.Strategy, hosts, autoSystemProxy, true, withHTTP)
	if err != nil {
		log.Printf("Start error: %v", err)
	}
}