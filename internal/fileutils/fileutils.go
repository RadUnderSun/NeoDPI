package fileutils

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
)

const DefaultStrategy = ""

type Config struct {
	Mode             string            `json:"mode"`
	HTTPProxy        bool              `json:"http_proxy"`
	Port             int               `json:"port"`
	HTTPPort         int               `json:"http_port"`
	Strategy         string            `json:"strategy"`
	DomainStrategies map[string]string `json:"domain_strategies"`
	SplitTunneling   bool              `json:"split_tunneling"`
	Timeout          float64           `json:"timeout"`
	Concurrency      int               `json:"concurrency"`
}

func GetBaseDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

func GetConfigPath() string {
	return filepath.Join(GetBaseDir(), "config.json")
}

func GetDomainsDir() string {
	d := filepath.Join(GetBaseDir(), "domains")
	os.MkdirAll(d, 0755)
	return d
}

func GetStrategiesDir() string {
	d := filepath.Join(GetBaseDir(), "strategies")
	os.MkdirAll(d, 0755)
	return d
}

func readCleanLines(filePath string, lowercase bool) []string {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil
	}
	seen := make(map[string]struct{})
	var lines []string
	for _, line := range strings.Split(string(data), "\n") {
		cleaned := strings.TrimSpace(line)
		if lowercase {
			cleaned = strings.ToLower(cleaned)
		}
		if cleaned == "" || strings.HasPrefix(cleaned, "#") {
			continue
		}
		if _, exists := seen[cleaned]; exists {
			continue
		}
		seen[cleaned] = struct{}{}
		lines = append(lines, cleaned)
	}
	return lines
}

func LoadDomainFile(filePath string) []string {
	return readCleanLines(filePath, true)
}

func LoadStrategies(filePath string) []string {
	lines := readCleanLines(filePath, false)
	if len(lines) == 0 {
		return []string{DefaultStrategy}
	}
	return lines
}

func LoadConfig() *Config {
	domDir := GetDomainsDir()
	entries, _ := filepath.Glob(filepath.Join(domDir, "*.txt"))
	if len(entries) == 0 {
		os.WriteFile(filepath.Join(domDir, "default.txt"), []byte("google.com"), 0644)
	}

	parentDir := filepath.Dir(domDir) 
	strategiesDir := filepath.Join(parentDir, "strategies")

	_ = os.MkdirAll(strategiesDir, 0755)

	strategyFile := filepath.Join(strategiesDir, "default.txt")

	if _, err := os.Stat(strategyFile); os.IsNotExist(err) {
		strategyContent := []byte("-Kt,h -An -Ku -a8 -s443+s -d443+s")
		os.WriteFile(strategyFile, strategyContent, 0644)
	}

	cfg := &Config{
		Mode:             "pac_auto",
		HTTPProxy:        false,
		Port:             1080,
		HTTPPort:         8888,
		Strategy:         DefaultStrategy,
		DomainStrategies: make(map[string]string),
		SplitTunneling:   true,
		Timeout:          10.0,
		Concurrency:      10,
	}

	path := GetConfigPath()
	data, err := os.ReadFile(path)
	if err == nil {
		var loaded map[string]interface{}
		if json.Unmarshal(data, &loaded) == nil {
			if v, ok := loaded["mode"].(string); ok {
				cfg.Mode = v
			}
			if v, ok := loaded["http_proxy"].(bool); ok {
				cfg.HTTPProxy = v
			}
			if v, ok := loaded["port"].(float64); ok {
				cfg.Port = int(v)
			}
			if v, ok := loaded["http_port"].(float64); ok {
				cfg.HTTPPort = int(v)
			}
			if v, ok := loaded["strategy"].(string); ok {
				cfg.Strategy = v
			}
			if v, ok := loaded["split_tunneling"].(bool); ok {
				cfg.SplitTunneling = v
			}
			if v, ok := loaded["timeout"].(float64); ok {
				cfg.Timeout = v
			}
			if v, ok := loaded["concurrency"].(float64); ok {
				cfg.Concurrency = int(v)
			}
			if v, ok := loaded["domain_strategies"].(map[string]interface{}); ok {
				for k, val := range v {
					if s, ok := val.(string); ok {
						cfg.DomainStrategies[k] = s
					}
				}
			}
		} else {
			log.Printf("config.json parse error: %v", err)
		}
	}

	if cfg.Mode != "pac_auto" && cfg.Mode != "pac_manual" && cfg.Mode != "pac_http" {
		cfg.Mode = "pac_auto"
	}
	return cfg
}

func SaveConfig(cfg *Config) {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return
	}
	os.WriteFile(GetConfigPath(), data, 0644)
}

func GetAvailableDomainLists() map[string][]string {
	lists := make(map[string][]string)
	pattern := filepath.Join(GetDomainsDir(), "*.txt")
	files, _ := filepath.Glob(pattern)
	for _, f := range files {
		doms := LoadDomainFile(f)
		if len(doms) > 0 {
			lists[filepath.Base(f)] = doms
		}
	}
	return lists
}

func GetAllDomains() []string {
	seen := make(map[string]struct{})
	var all []string
	for _, doms := range GetAvailableDomainLists() {
		for _, d := range doms {
			if _, exists := seen[d]; !exists {
				seen[d] = struct{}{}
				all = append(all, d)
			}
		}
	}
	return all
}