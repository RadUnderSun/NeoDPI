package autohostlister

import (
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"net"
	"sync"
	"time"
)

type AutoHostlister struct {
	HandshakeTimeout float64
	CooldownSec      float64
	CanaryHost       string
	CanaryPort       int
	OnTimeout        func(string)

	listener      net.Listener
	mu            sync.Mutex
	activeChecks  map[string]struct{}
	cooldowns     map[string]time.Time
	running       bool
	stopCh        chan struct{}
}

func New(handshakeTimeout, cooldownSec float64) *AutoHostlister {
	return &AutoHostlister{
		HandshakeTimeout: handshakeTimeout,
		CooldownSec:      cooldownSec,
		CanaryHost:       "ya.ru",
		CanaryPort:       443,
		activeChecks:     make(map[string]struct{}),
		cooldowns:        make(map[string]time.Time),
		stopCh:           make(chan struct{}),
	}
}

func (a *AutoHostlister) IsRunning() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.running
}

func (a *AutoHostlister) Start(host string, port int) error {
	if a.IsRunning() {
		return nil
	}
	addr := fmt.Sprintf("%s:%d", host, port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	a.mu.Lock()
	a.listener = ln
	a.running = true
	a.mu.Unlock()

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				select {
				case <-a.stopCh:
					return
				default:
					continue
				}
			}
			go a.handleClient(conn)
		}
	}()
	log.Printf("AutoHostlister listening on %s", addr)
	return nil
}

func (a *AutoHostlister) Stop() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.running {
		return
	}
	close(a.stopCh)
	if a.listener != nil {
		a.listener.Close()
	}
	a.running = false
	a.activeChecks = make(map[string]struct{})
	a.cooldowns = make(map[string]time.Time)
	a.stopCh = make(chan struct{})
	log.Println("AutoHostlister stopped")
}

func (a *AutoHostlister) handleClient(conn net.Conn) {
	defer conn.Close()
	var remoteConn net.Conn
	defer func() {
		if remoteConn != nil {
			remoteConn.Close()
		}
	}()

	header := make([]byte, 2)
	if _, err := io.ReadFull(conn, header); err != nil {
		return
	}
	if header[0] != 0x05 {
		return
	}
	nmethods := int(header[1])
	methods := make([]byte, nmethods)
	io.ReadFull(conn, methods)
	conn.Write([]byte{0x05, 0x00})

	reqHeader := make([]byte, 4)
	if _, err := io.ReadFull(conn, reqHeader); err != nil {
		return
	}
	cmd := reqHeader[1]
	atyp := reqHeader[3]

	if cmd != 0x01 {
		conn.Write([]byte{0x05, 0x07, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}

	var domain string
	var port uint16

	switch atyp {
	case 0x01:
		ip := make([]byte, 4)
		io.ReadFull(conn, ip)
		domain = net.IP(ip).String()
	case 0x03:
		dlenBuf := make([]byte, 1)
		io.ReadFull(conn, dlenBuf)
		dlen := int(dlenBuf[0])
		domainBuf := make([]byte, dlen)
		io.ReadFull(conn, domainBuf)
		domain = string(domainBuf)
	case 0x04:
		ip := make([]byte, 16)
		io.ReadFull(conn, ip)
		domain = net.IP(ip).String()
	default:
		return
	}

	portBuf := make([]byte, 2)
	io.ReadFull(conn, portBuf)
	port = binary.BigEndian.Uint16(portBuf)

	target := fmt.Sprintf("%s:%d", domain, port)
	t0 := time.Now()

	timeout := time.Duration(a.HandshakeTimeout * float64(time.Second))
	remoteConn, err := net.DialTimeout("tcp", target, timeout)
	if err != nil {
		log.Printf("TIMEOUT (TCP) | %s", target)
		conn.Write([]byte{0x05, 0x04, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		a.scheduleTimeoutCheck(domain)
		return
	}

	conn.Write([]byte{0x05, 0x00, 0x00, 0x01, 0, 0, 0, 0, 0, 0})

	firstOut := make([]byte, 8192)
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	n, err := conn.Read(firstOut)
	conn.SetReadDeadline(time.Time{})
	if err != nil || n == 0 {
		return
	}
	remoteConn.Write(firstOut[:n])

	firstIn := make([]byte, 8192)
	remoteConn.SetReadDeadline(time.Now().Add(timeout))
	m, err := remoteConn.Read(firstIn)
	remoteConn.SetReadDeadline(time.Time{})
	ms := time.Since(t0).Milliseconds()

	if err != nil || m == 0 {
		log.Printf("RESET (EOF)   | %s (%d ms)", target, ms)
		a.scheduleTimeoutCheck(domain)
		return
	}
	log.Printf("OK            | %s (%d ms)", target, ms)
	conn.Write(firstIn[:m])

	done := make(chan struct{}, 2)
	go func() {
		io.Copy(remoteConn, conn)
		done <- struct{}{}
	}()
	go func() {
		io.Copy(conn, remoteConn)
		done <- struct{}{}
	}()
	<-done
}

func (a *AutoHostlister) isValidDomain(domain string) bool {
	if domain == "" || domain == "unknown" {
		return false
	}
	if net.ParseIP(domain) != nil {
		return false
	}
	return true
}

func (a *AutoHostlister) scheduleTimeoutCheck(domain string) {
	if !a.isValidDomain(domain) {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()

	if _, active := a.activeChecks[domain]; active {
		return
	}
	now := time.Now()
	if last, ok := a.cooldowns[domain]; ok {
		if now.Sub(last).Seconds() < a.CooldownSec {
			return
		}
	}
	a.activeChecks[domain] = struct{}{}
	go a.processTimeout(domain)
}

func (a *AutoHostlister) checkInternet() bool {
	conn, err := net.DialTimeout("tcp",
		fmt.Sprintf("%s:%d", a.CanaryHost, a.CanaryPort),
		1500*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

func (a *AutoHostlister) processTimeout(domain string) {
	defer func() {
		a.mu.Lock()
		delete(a.activeChecks, domain)
		a.mu.Unlock()
	}()

	if !a.checkInternet() {
		log.Printf("Canary %s unreachable, skipping check for %s", a.CanaryHost, domain)
		return
	}

	a.mu.Lock()
	a.cooldowns[domain] = time.Now()
	a.mu.Unlock()

	log.Printf("Triggered autohostlist candidate: %s", domain)
	if a.OnTimeout != nil {
		a.OnTimeout(domain)
	}
}