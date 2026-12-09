package runner

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"neodpi/internal/autohostlister"
	"neodpi/internal/systemproxy"
)

type Runner struct {
	BinaryPath   string
	processes    []*exec.Cmd
	sysProxy     *systemproxy.Manager
	pacPath      string
	httpServer   *http.Server
	PacURL       string
	rulesFiles   []string
	Hostlister   *autohostlister.AutoHostlister
	HostlisterPort int

	activeHost     string
	pacPort        int
	nextPort       int
	routes         []route
	strategyToPort map[string]int
	fallbackPort   int
	autoSysProxy   bool
	mu             sync.Mutex
	HTTPProxyURL   string
}

type route struct {
	port    int
	domains []string
}

func NewRunner(binaryRelPath string) *Runner {
	r := &Runner{
		BinaryPath:     resolveBinary(binaryRelPath),
		sysProxy:       systemproxy.NewManager(),
		Hostlister:     autohostlister.New(3.0, 300.0),
		activeHost:     "127.0.0.1",
		pacPort:        1080,
		nextPort:       1081,
		strategyToPort: make(map[string]int),
		fallbackPort:   -1,
		autoSysProxy:   true,
	}
	baseDir := getBaseDir()
	r.pacPath = filepath.Join(baseDir, "proxy.pac")
	return r
}

func getBaseDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

func resolveBinary(relPath string) string {
	baseDir := getBaseDir()
	path := filepath.Join(baseDir, relPath)
	if _, err := os.Stat(path); err == nil {
		return path
	}
	return relPath
}

func (r *Runner) IsRunning() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, cmd := range r.processes {
		if cmd.Process != nil {
			if cmd.ProcessState == nil || !cmd.ProcessState.Exited() {
				return true
			}
		}
	}
	if r.httpServer != nil {
		return true
	}
	return r.Hostlister.IsRunning()
}

func (r *Runner) spawnInstance(host string, port int, strategy string) error {
	args := []string{
		"-i", host,
		"-p", fmt.Sprintf("%d", port),
		"-I", "0.0.0.0",
	}
	args = append(args, strings.Fields(strategy)...)

	log.Printf("Spawning ciadpi on %s:%d | cmd: %s %s", host, port, r.BinaryPath, strings.Join(args, " "))
	cmd := exec.Command(r.BinaryPath, args...)
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("ciadpi start failed (%s): %w", strategy, err)
	}

	time.Sleep(200 * time.Millisecond)
	if cmd.ProcessState != nil && cmd.ProcessState.Exited() {
		return fmt.Errorf("ciadpi exited immediately (%s)", strategy)
	}
	r.processes = append(r.processes, cmd)
	return nil
}

func (r *Runner) buildPAC(host string, routes []route, fallbackPort int) string {
	var rulesJS []string
	for _, rt := range routes {
		for _, dom := range rt.domains {
			if strings.HasPrefix(dom, "*.") {
				suffix := dom[1:]
				rulesJS = append(rulesJS,
					fmt.Sprintf(`  if (host.endsWith("%s")) return "SOCKS5 %s:%d";`, suffix, host, rt.port))
			} else {
				rulesJS = append(rulesJS,
					fmt.Sprintf(`  if (host === "%s") return "SOCKS5 %s:%d";`, dom, host, rt.port))
			}
		}
	}

	var defaultReturn string
	if r.HostlisterPort > 0 {
		defaultReturn = fmt.Sprintf(`"SOCKS5 %s:%d"`, host, r.HostlisterPort)
	} else if fallbackPort >= 0 {
		defaultReturn = fmt.Sprintf(`"SOCKS5 %s:%d"`, host, fallbackPort)
	} else {
		defaultReturn = `"DIRECT"`
	}

	pac := "function FindProxyForURL(url, host) {\n"
	pac += strings.Join(rulesJS, "\n")
	pac += fmt.Sprintf("\n  return %s;\n}\n", defaultReturn)

	os.WriteFile(r.pacPath, []byte(pac), 0644)
	return pac
}

func (r *Runner) startPACServer(host string, port int, pacText string) error {
	addr := fmt.Sprintf("%s:%d", host, port)
	mux := http.NewServeMux()
	mux.HandleFunc("/proxy.pac", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/x-ns-proxy-autoconfig")
		w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		w.Write([]byte(pacText))
	})

	r.httpServer = &http.Server{Addr: addr, Handler: mux}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	go r.httpServer.Serve(ln)
	r.PacURL = fmt.Sprintf("http://%s:%d/proxy.pac", host, port)
	log.Printf("PAC server started at %s", r.PacURL)
	return nil
}

func (r *Runner) setSystemProxy(pacURL string) {
	if pacURL != "" {
		r.sysProxy.Enable(pacURL)
	} else {
		r.sysProxy.Disable()
	}
}

func (r *Runner) startHTTPGateway(host string, httpPort int, routes []route, fallbackPort int) error {
	baseDir := getBaseDir()
	args := []string{
		"-c",
		"import asyncio; asyncio.set_event_loop(asyncio.new_event_loop()); from pproxy.server import main; main()",
		"-l", fmt.Sprintf("http://%s:%d", host, httpPort),
	}

	for _, rt := range routes {
		if len(rt.domains) == 0 {
			continue
		}
		rulesFile := filepath.Join(baseDir, fmt.Sprintf("rules_%d.txt", rt.port))
		var regexLines []string
		for _, dom := range rt.domains {
			if strings.HasPrefix(dom, "*.") {
				root := strings.ReplaceAll(dom[2:], ".", `\\.`)
				regexLines = append(regexLines, fmt.Sprintf(`.+\.%s$`, root))
			} else {
				exact := strings.ReplaceAll(dom, ".", `\\.`)
				regexLines = append(regexLines, fmt.Sprintf(`^%s$`, exact))
			}
		}
		content := strings.Join(regexLines, "\n") + "\n"
		os.WriteFile(rulesFile, []byte(content), 0644)
		r.rulesFiles = append(r.rulesFiles, rulesFile)
		args = append(args, "-r", fmt.Sprintf("socks5://%s:%d?%s", host, rt.port, rulesFile))
	}
	if fallbackPort >= 0 {
		args = append(args, "-r", fmt.Sprintf("socks5://%s:%d", host, fallbackPort))
	}

	log.Printf("Starting routed HTTP gateway: python3 %s", strings.Join(args, " "))
	cmd := exec.Command("python3", args...)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("pproxy start failed: %w", err)
	}
	time.Sleep(300 * time.Millisecond)
	r.processes = append(r.processes, cmd)
	r.HTTPProxyURL = fmt.Sprintf("http://%s:%d", host, httpPort)
	return nil
}

func (r *Runner) Start(host string, port, httpPort int, strategy string, hosts []string, autoSysProxy, withPAC, withHTTP bool) error {
	if r.IsRunning() {
		return nil
	}
	if _, err := os.Stat(r.BinaryPath); os.IsNotExist(err) {
		return fmt.Errorf("binary not found: %s", r.BinaryPath)
	}
	if runtime.GOOS != "windows" {
		os.Chmod(r.BinaryPath, 0755)
	}

	if !withPAC {
		return r.spawnInstance(host, port, strategy)
	}

	socksPort := port + 1
	if err := r.spawnInstance(host, socksPort, strategy); err != nil {
		r.Stop()
		return err
	}

	var routes []route
	fallbackPort := -1
	if len(hosts) > 0 {
		routes = []route{{port: socksPort, domains: hosts}}
	} else {
		fallbackPort = socksPort
	}

	r.HostlisterPort = socksPort + 1
	r.Hostlister.Start(host, r.HostlisterPort)

	r.activeHost = host
	r.pacPort = port
	r.autoSysProxy = autoSysProxy
	r.routes = routes
	r.strategyToPort = map[string]int{strategy: socksPort}
	r.fallbackPort = fallbackPort
	r.nextPort = r.HostlisterPort + 1

	pacText := r.buildPAC(host, routes, fallbackPort)
	if err := r.startPACServer(host, port, pacText); err != nil {
		r.Stop()
		return err
	}

	if withHTTP {
		if err := r.startHTTPGateway(host, httpPort, routes, fallbackPort); err != nil {
			r.Stop()
			return err
		}
	}

	if autoSysProxy && r.PacURL != "" {
		r.setSystemProxy(r.PacURL)
	}
	return nil
}

func (r *Runner) StartMulti(strategyMap map[string][]string, host string, basePort, httpPort int, fallbackStrategy string, autoSysProxy, withHTTP bool) error {
	if r.IsRunning() {
		return nil
	}
	if _, err := os.Stat(r.BinaryPath); os.IsNotExist(err) {
		return fmt.Errorf("binary not found: %s", r.BinaryPath)
	}
	if runtime.GOOS != "windows" {
		os.Chmod(r.BinaryPath, 0755)
	}

	var routes []route
	currentPort := basePort + 1
	r.strategyToPort = make(map[string]int)

	for strat, domains := range strategyMap {
		if len(domains) == 0 {
			continue
		}
		if err := r.spawnInstance(host, currentPort, strat); err != nil {
			r.Stop()
			return err
		}
		r.strategyToPort[strat] = currentPort
		routes = append(routes, route{port: currentPort, domains: domains})
		currentPort++
	}

	fallbackPort := -1
	if fallbackStrategy != "" {
		if err := r.spawnInstance(host, currentPort, fallbackStrategy); err != nil {
			r.Stop()
			return err
		}
		fallbackPort = currentPort
		currentPort++
	}

	r.HostlisterPort = currentPort
	r.Hostlister.Start(host, r.HostlisterPort)
	currentPort++

	r.activeHost = host
	r.pacPort = basePort
	r.autoSysProxy = autoSysProxy
	r.routes = routes
	r.fallbackPort = fallbackPort
	r.nextPort = currentPort

	pacText := r.buildPAC(host, routes, fallbackPort)
	if err := r.startPACServer(host, basePort, pacText); err != nil {
		r.Stop()
		return err
	}

	if withHTTP && (len(routes) > 0 || fallbackPort >= 0) {
		if err := r.startHTTPGateway(host, httpPort, routes, fallbackPort); err != nil {
			r.Stop()
			return err
		}
	}

	if autoSysProxy && r.PacURL != "" {
		r.setSystemProxy(r.PacURL)
	}
	return nil
}

func (r *Runner) AddDynamicRoute(strategy, domain string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.isRunningLocked() {
		return
	}

	port, exists := r.strategyToPort[strategy]
	if !exists {
		port = r.nextPort
		r.nextPort++
		r.spawnInstance(r.activeHost, port, strategy)
		r.strategyToPort[strategy] = port
		r.routes = append(r.routes, route{port: port, domains: []string{domain}})
	} else {
		for i := range r.routes {
			if r.routes[i].port == port {
				found := false
				for _, d := range r.routes[i].domains {
					if d == domain {
						found = true
						break
					}
				}
				if !found {
					r.routes[i].domains = append(r.routes[i].domains, domain)
				}
				break
			}
		}
	}

	pacText := r.buildPAC(r.activeHost, r.routes, r.fallbackPort)
	if r.httpServer != nil {
		r.httpServer.Close()
		r.httpServer = nil
	}
	r.startPACServer(r.activeHost, r.pacPort, pacText)
	if r.autoSysProxy {
		r.PacURL = fmt.Sprintf("http://%s:%d/proxy.pac?v=%d", r.activeHost, r.pacPort, time.Now().Unix())
		r.setSystemProxy(r.PacURL)
	}
}

func (r *Runner) isRunningLocked() bool {
	for _, cmd := range r.processes {
		if cmd.Process != nil && (cmd.ProcessState == nil || !cmd.ProcessState.Exited()) {
			return true
		}
	}
	return r.httpServer != nil || r.Hostlister.IsRunning()
}

func (r *Runner) Stop() {
	if !r.IsRunning() {
		return
	}
	log.Printf("Stopping ByeDPIRunner (%d processes)", len(r.processes))
	r.setSystemProxy("")
	r.Hostlister.Stop()
	r.HostlisterPort = 0

	if r.httpServer != nil {
		r.httpServer.Close()
		r.httpServer = nil
	}
	r.PacURL = ""
	r.HTTPProxyURL = ""

	for _, cmd := range r.processes {
		if cmd.Process != nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	}
	r.processes = nil

	for _, rf := range r.rulesFiles {
		os.Remove(rf)
	}
	r.rulesFiles = nil
	r.routes = nil
	r.strategyToPort = make(map[string]int)
}

func (r *Runner) ProcessCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.processes)
}