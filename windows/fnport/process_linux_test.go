package main

import (
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/YUNGSLXRD/fnport/windows/internal/wnet"
)

func TestLinuxProcessRouting(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Base(exe)
	names, err := wnet.ProcessNames()
	if err != nil || !slices.Contains(names, name) {
		t.Fatalf("process picker missing %q: %v", name, err)
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	tcp, err := net.Dial("tcp4", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer tcp.Close()
	udp, err := net.Dial("udp4", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	wild, err := net.ListenUDP("udp4", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer wild.Close()
	dst := listener.Addr().(*net.TCPAddr).AddrPort()
	r := &connectionRouter{settings: connectionSettings{Enabled: true, Processes: []string{name}}}
	for _, tc := range []struct {
		proto uint8
		src   netip.AddrPort
	}{
		{6, tcp.LocalAddr().(*net.TCPAddr).AddrPort()},
		{17, udp.LocalAddr().(*net.UDPAddr).AddrPort()},
		{17, netip.AddrPortFrom(dst.Addr(), wild.LocalAddr().(*net.UDPAddr).AddrPort().Port())},
	} {
		owner, err := wnet.ConnectionOwner(tc.proto, tc.src, dst)
		if err != nil || int(owner.PID) != os.Getpid() || owner.Name != name {
			t.Fatalf("protocol %d %s: owner %+v: %v", tc.proto, tc.src, owner, err)
		}
		if !r.settings.selects(owner, "") || (tc.proto == 17 && !r.selectedUDP(tc.src, dst, false)) {
			t.Fatalf("selected process missed: %+v", owner)
		}
	}
	src := udp.LocalAddr().(*net.UDPAddr).AddrPort()
	r.settings.Processes = []string{name + ".other"}
	if r.selectedUDP(src, dst, false) {
		t.Fatal("unselected process entered tunnel")
	}
	other := netip.AddrPortFrom(dst.Addr(), 1)
	if _, err := wnet.ConnectionOwner(17, src, other); err == nil {
		t.Fatal("connected UDP matched another peer")
	}
}

// Run in a new network namespace. A local SOCKS echo server is the only
// possible route to the test destination: there is no physical uplink.
func TestLinuxProcessTunnel(t *testing.T) {
	if os.Getenv("FNPORT_TEST_TUN") != "1" {
		t.Skip("requires isolated network namespace")
	}
	ifaces, err := net.Interfaces()
	if err != nil || len(ifaces) != 1 || ifaces[0].Name != "lo" || ifaces[0].Flags&net.FlagUp == 0 {
		t.Fatal("run in a fresh network namespace with loopback up")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	m := newTransportMock(t)
	m.start()
	dev, ip, err := wnet.OpenTun("fnport", []netip.Prefix{netip.MustParsePrefix("0.0.0.0/1"), netip.MustParsePrefix("128.0.0.0/1")})
	if err != nil {
		t.Fatal(err)
	}
	tr, err := newTCPRelay(dev)
	if err != nil {
		dev.Close()
		t.Fatal(err)
	}
	defer tr.close()
	r := &connectionRouter{settings: connectionSettings{Enabled: true, Protocol: "custom", Processes: []string{filepath.Base(exe)}}}
	r.transport.Store(transportClient(m))
	tr.captureAll, tr.connection = true, r
	e := newEngine(&config{captureAll: true}, dev, ip, tr)
	defer e.close()
	e.connection = r
	go e.run()
	for _, network := range []string{"udp4", "tcp4"} {
		c, err := net.DialTimeout(network, "198.51.100.1:12345", 3*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(3 * time.Second))
		if _, err := io.WriteString(c, "fnport"); err != nil {
			t.Fatal(err)
		}
		var reply [6]byte
		if _, err := io.ReadFull(c, reply[:]); err != nil || string(reply[:]) != "fnport" {
			t.Fatalf("%s process tunnel: %q, %v", network, reply, err)
		}
	}
	if r.conns.Load() != 2 {
		t.Fatalf("tunneled %d of 2 flows", r.conns.Load())
	}
}
