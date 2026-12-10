package tester

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/proxy"
)

type StrategyResult struct {
	Strategy       string
	Passed         int
	Total          int
	AvgLatencyMs   float64
	WorkingDomains []string
	FailedDomains  []string
	SampleError    string
}

func (s *StrategyResult) SuccessRate() float64 {
	if s.Total == 0 {
		return 0
	}
	return float64(s.Passed) / float64(s.Total) * 100.0
}

type checkResult struct {
	domain  string
	ok      bool
	latency float64
	errMsg  string
}

func checkDomainCurl(domain, proxyHost string, timeout float64) checkResult {
	url := fmt.Sprintf("https://%s/", domain)
	isDirect := proxyHost == ""

	connectTimeout := timeout
	maxTime := timeout + 1.5
	if isDirect {
		connectTimeout = math.Min(timeout, 2.0)
		maxTime = 2.5
	}

	mode := "DIRECT"
	if !isDirect {
		mode = fmt.Sprintf("PROXY(%s)", proxyHost)
	}

	dialer := &net.Dialer{
		Timeout: time.Duration(connectTimeout * float64(time.Second)),
	}

	transport := &http.Transport{
		TLSClientConfig:   &tls.Config{InsecureSkipVerify: true},
		DisableKeepAlives: true,
	}

	if isDirect {
		transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			return dialer.DialContext(ctx, "tcp4", addr)
		}
	} else {
		socksDialer, err := proxy.SOCKS5("tcp", proxyHost, nil, dialer)
		if err != nil {
			log.Printf("[%s] FAIL | %s -> %v", mode, domain, err)
			return checkResult{domain: domain, ok: false, errMsg: fmt.Sprintf("%s: %v", domain, err)}
		}
		transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			return socksDialer.Dial("tcp", addr)
		}
	}

	client := &http.Client{
		Transport: transport,
		Timeout:   time.Duration(maxTime * float64(time.Second)),
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		log.Printf("[%s] FAIL | %s -> %v", mode, domain, err)
		return checkResult{domain: domain, ok: false, errMsg: fmt.Sprintf("%s: %v", domain, err)}
	}

	req.Header.Set("Range", "bytes=0-65535")
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")

	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("[%s] FAIL | %s -> %v", mode, domain, err)
		return checkResult{domain: domain, ok: false, errMsg: fmt.Sprintf("%s: %v", domain, err)}
	}
	defer resp.Body.Close()

	written, err := io.Copy(io.Discard, io.LimitReader(resp.Body, 65536))
	sec := time.Since(start).Seconds()
	code := resp.StatusCode
	sizeBytes := int(written)

	if err != nil && sizeBytes == 0 {
		log.Printf("[%s] FAIL | %s -> %v", mode, domain, err)
		return checkResult{domain: domain, ok: false, errMsg: fmt.Sprintf("%s: %v", domain, err)}
	}

	if code > 0 && code < 500 {
		if isDirect && sizeBytes < 65536 {
			errMsg := fmt.Sprintf("HTTP %d, payload too small (%d B < 65536 B)", code, sizeBytes)
			log.Printf("[%s] BAD PAYLOAD | %s -> %s", mode, domain, errMsg)
			return checkResult{domain: domain, ok: false, errMsg: fmt.Sprintf("%s: %s", domain, errMsg)}
		}
		log.Printf("[%s] OK   | %s -> HTTP %d, %d B (%.1f ms)", mode, domain, code, sizeBytes, sec*1000)
		return checkResult{domain: domain, ok: true, latency: sec * 1000}
	}

	errMsg := fmt.Sprintf("HTTP %d", code)
	log.Printf("[%s] FAIL | %s -> %s", mode, domain, errMsg)
	return checkResult{domain: domain, ok: false, errMsg: fmt.Sprintf("%s: %s", domain, errMsg)}
}

func parseDomainRules(rawDomains []string) []struct {
	probe   string
	targets []string
} {
	var parsed []struct {
		probe   string
		targets []string
	}
	for _, line := range rawDomains {
		if idx := strings.Index(line, "#"); idx >= 0 {
			line = line[:idx]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if idx := strings.Index(line, "->"); idx >= 0 {
			probe := strings.TrimSpace(line[:idx])
			targetsPart := line[idx+2:]
			probe = strings.TrimPrefix(probe, "*.")
			var targets []string
			for _, t := range strings.Split(targetsPart, ",") {
				t = strings.TrimSpace(t)
				if t != "" {
					targets = append(targets, t)
				}
			}
			if probe != "" && len(targets) > 0 {
				parsed = append(parsed, struct {
					probe   string
					targets []string
				}{probe, targets})
			}
		} else if strings.HasPrefix(line, "*.") {
			root := strings.TrimSpace(line[2:])
			if root != "" {
				parsed = append(parsed, struct {
					probe   string
					targets []string
				}{root, []string{"*." + root}})
			}
		} else {
			parsed = append(parsed, struct {
				probe   string
				targets []string
			}{line, []string{line}})
		}
	}
	return parsed
}

func probeDomains(domains []string, proxyHost string, timeout float64, maxConcurrency int) ([]string, []string, float64, string) {
	rules := parseDomainRules(domains)
	if len(rules) == 0 {
		return nil, nil, 0, ""
	}

	sem := make(chan struct{}, maxConcurrency)
	uniqueProbes := make(map[string]struct{})
	var probes []string
	for _, r := range rules {
		if _, exists := uniqueProbes[r.probe]; !exists {
			uniqueProbes[r.probe] = struct{}{}
			probes = append(probes, r.probe)
		}
	}

	var wg sync.WaitGroup
	results := make([]checkResult, len(probes))
	for i, probe := range probes {
		wg.Add(1)
		go func(idx int, p string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[idx] = checkDomainCurl(p, proxyHost, timeout)
		}(i, probe)
	}
	wg.Wait()

	probeStatus := make(map[string]checkResult)
	for _, res := range results {
		probeStatus[res.domain] = res
	}

	var working, failed []string
	var latencies []float64
	var firstErr string

	for _, rule := range rules {
		res := probeStatus[rule.probe]
		if res.ok {
			latencies = append(latencies, res.latency)
			for _, t := range rule.targets {
				if !contains(working, t) {
					working = append(working, t)
				}
			}
		} else {
			for _, t := range rule.targets {
				if !contains(failed, t) {
					failed = append(failed, t)
				}
			}
			if firstErr == "" && res.errMsg != "" {
				firstErr = res.errMsg
			}
		}
	}

	avgLat := math.Inf(1)
	if len(latencies) > 0 {
		sum := 0.0
		for _, l := range latencies {
			sum += l
		}
		avgLat = sum / float64(len(latencies))
	}
	return working, failed, avgLat, firstErr
}

func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

func CheckDirectAccess(domains []string, timeout float64, maxConcurrency int) ([]string, []string) {
	if len(domains) == 0 {
		return nil, nil
	}
	log.Printf("Checking direct access for %d domains", len(domains))
	working, failed, _, _ := probeDomains(domains, "", timeout, maxConcurrency)
	log.Printf("Direct access result: OK=%v | NEED_BYPASS=%v", working, failed)
	return working, failed
}

func runSingleStrategyTest(idx, total int, strategyRaw string, domains []string, basePort int, timeout float64, maxConcurrency int, binaryPath string, onProgress func(int, int, StrategyResult)) StrategyResult {
	cleanStrategy := strings.ReplaceAll(strategyRaw, "{sni}", "google.com")
	currentPort := basePort + idx
	log.Printf("[Parallel %d/%d] Starting test for strategy: %s on port %d", idx, total, cleanStrategy, currentPort)

	r := NewTestRunner(binaryPath)
	var res StrategyResult

	err := r.StartSimple("127.0.0.1", currentPort, cleanStrategy)
	if err != nil {
		rules := parseDomainRules(domains)
		totalTargets := 0
		for _, rule := range rules {
			totalTargets += len(rule.targets)
		}
		res = StrategyResult{
			Strategy:       cleanStrategy,
			Passed:         0,
			Total:          totalTargets,
			AvgLatencyMs:   0,
			WorkingDomains: nil,
			FailedDomains:  domains,
			SampleError:    err.Error(),
		}
	} else {
		proxyHost := fmt.Sprintf("127.0.0.1:%d", currentPort)
		working, failed, avgLat, sampleErr := probeDomains(domains, proxyHost, timeout, maxConcurrency)
		rules := parseDomainRules(domains)
		totalTargets := 0
		for _, rule := range rules {
			totalTargets += len(rule.targets)
		}
		avg := 0.0
		if len(working) > 0 && !math.IsInf(avgLat, 1) {
			avg = math.Round(avgLat*10) / 10
		}
		res = StrategyResult{
			Strategy:       cleanStrategy,
			Passed:         len(working),
			Total:          totalTargets,
			AvgLatencyMs:   avg,
			WorkingDomains: working,
			FailedDomains:  failed,
			SampleError:    sampleErr,
		}
		log.Printf("[Parallel %d/%d] Result for %s: Passed=%d/%d", idx, total, cleanStrategy, res.Passed, res.Total)
	}
	r.Stop()

	if onProgress != nil {
		onProgress(idx, total, res)
	}
	return res
}

type ProgressFunc func(int, int, StrategyResult)

func TestStrategiesParallel(strategies, domains []string, baseTestPort int, timeout float64, maxConcurrencyPerStrategy, globalMaxConcurrency int, binaryPath string, onProgress ProgressFunc) []StrategyResult {
	if len(strategies) == 0 || len(domains) == 0 {
		return nil
	}
	total := len(strategies)
	sem := make(chan struct{}, globalMaxConcurrency)
	var mu sync.Mutex
	var results []StrategyResult
	completedCount := 0

	var wg sync.WaitGroup
	for i, strat := range strategies {
		wg.Add(1)
		go func(idx int, s string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			res := runSingleStrategyTest(idx+1, total, s, domains, baseTestPort, timeout, maxConcurrencyPerStrategy, binaryPath, nil)

			mu.Lock()
			completedCount++
			results = append(results, res)
			mu.Unlock()

			if onProgress != nil {
				onProgress(completedCount, total, res)
			}
		}(i, strat)
	}
	wg.Wait()

	sort.Slice(results, func(i, j int) bool {
		if results[i].Passed != results[j].Passed {
			return results[i].Passed > results[j].Passed
		}
		latI := results[i].AvgLatencyMs
		latJ := results[j].AvgLatencyMs
		if results[i].Passed == 0 {
			latI = math.Inf(1)
		}
		if results[j].Passed == 0 {
			latJ = math.Inf(1)
		}
		return latI < latJ
	})
	return results
}

func TestStrategiesSync(strategies, domains []string, testPort int, timeout float64, maxConcurrency, globalMax int, binaryPath string, onProgress ProgressFunc) []StrategyResult {
	return TestStrategiesParallel(strategies, domains, testPort, timeout, maxConcurrency, globalMax, binaryPath, onProgress)
}

func AssignBestStrategies(results []StrategyResult) map[string][]string {
	type entry struct {
		latency  float64
		strategy string
	}
	domainBest := make(map[string]entry)

	for _, res := range results {
		if res.Passed == 0 {
			continue
		}
		for _, dom := range res.WorkingDomains {
			prev, exists := domainBest[dom]
			if !exists || res.AvgLatencyMs < prev.latency {
				domainBest[dom] = entry{latency: res.AvgLatencyMs, strategy: res.Strategy}
			}
		}
	}

	grouped := make(map[string][]string)
	var keys []string
	for dom := range domainBest {
		keys = append(keys, dom)
	}
	sort.Strings(keys)
	for _, dom := range keys {
		e := domainBest[dom]
		grouped[e.strategy] = append(grouped[e.strategy], dom)
	}
	return grouped
}

type TestRunner struct {
	binaryPath string
	cmd        *exec.Cmd
}

func NewTestRunner(binaryPath string) *TestRunner {
	return &TestRunner{binaryPath: binaryPath}
}

func (t *TestRunner) StartSimple(host string, port int, strategy string) error {
	args := []string{
		"-i", host,
		"-p", fmt.Sprintf("%d", port),
		"-I", "0.0.0.0",
	}
	args = append(args, strings.Fields(strategy)...)
	t.cmd = exec.Command(t.binaryPath, args...)
	if err := t.cmd.Start(); err != nil {
		return err
	}
	time.Sleep(200 * time.Millisecond)
	if t.cmd.ProcessState != nil && t.cmd.ProcessState.Exited() {
		return fmt.Errorf("ciadpi exited immediately")
	}
	return nil
}

func (t *TestRunner) Stop() {
	if t.cmd != nil && t.cmd.Process != nil {
		t.cmd.Process.Kill()
		t.cmd.Wait()
	}
}