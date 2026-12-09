package autohostlister

import (
	"log"
	"os/exec"
	"sync"

	"neodpi/internal/tester"
)

func Notify(title, body string) {
	if path, err := exec.LookPath("notify-send"); err == nil {
		exec.Command(path, "-a", "NeoDPI", "-i", "network-transmit-receive", title, body).Run()
	}
}

func MakeAutoSolver(
	hostlister *AutoHostlister,
	binaryPath string,
	strategies []string,
	onFound func(string, string),
	addDynamicRoute func(string, string),
) func(string) {
	var solveLock sync.Mutex

	return func(domain string) {
		solveLock.Lock()
		defer solveLock.Unlock()

		Notify("NeoDPI: AutoHostlist", "Timeout on "+domain+". Searching strategy...")

		results := tester.TestStrategiesSync(
			strategies,
			[]string{domain},
			10900,
			3.0,
			1,
			4,
			binaryPath,
			nil,
		)

		bestMap := tester.AssignBestStrategies(results)
		if len(bestMap) == 0 {
			Notify("NeoDPI: AutoHostlist", "No working strategy found for "+domain)
			return
		}

		var bestStrategy string
		for s := range bestMap {
			bestStrategy = s
			break
		}

		addDynamicRoute(bestStrategy, domain)
		if onFound != nil {
			onFound(bestStrategy, domain)
		}
		Notify("NeoDPI: Bypass Ready", "Strategy applied for "+domain+". Refresh page.")
		log.Printf("Auto-resolved strategy for %s: %s", domain, bestStrategy)
	}
}