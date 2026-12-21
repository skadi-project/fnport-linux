package wnet

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"
)

var tunAddr = netip.MustParsePrefix("10.254.77.2/30")
var TunDNSAddr = netip.MustParseAddr("10.254.77.1")

type linuxTun struct {
	file  *os.File
	mu    sync.Mutex // serialize dynamic routes with teardown, never with a blocking Read
	index int
}

func (d *linuxTun) ReadPacket(buf []byte) (int, error) { return d.file.Read(buf) }

func (d *linuxTun) WritePacket(pkt []byte) error {
	_, err := d.file.Write(pkt)
	return err
}

// Non-persistent TUN: the kernel removes the link and all of its routes on
// the last close, including process death. resolved forgets per-link DNS too.
func (d *linuxTun) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.index = 0
	return d.file.Close()
}

func (d *linuxTun) AddRoute(p netip.Prefix) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.index == 0 {
		return os.ErrClosed
	}
	if !p.IsValid() || !p.Addr().Is4() {
		return fmt.Errorf("ожидалась сеть IPv4: %s", p)
	}
	// Never replace another program's route. Always use the TUN address as source.
	return netlink.RouteAdd(&netlink.Route{
		LinkIndex: d.index, Scope: netlink.SCOPE_LINK, Src: tunAddr.Addr().AsSlice(),
		Dst: &net.IPNet{IP: p.Masked().Addr().AsSlice(), Mask: net.CIDRMask(p.Bits(), 32)},
	})
}

func OpenTun(name string, routes []netip.Prefix) (Dev, netip.Addr, error) {
	return OpenTunWithDNS(name, routes, nil)
}

func OpenTunWithDNS(name string, routes []netip.Prefix, dns []netip.Addr) (Dev, netip.Addr, error) {
	if !IsElevated() {
		return nil, netip.Addr{}, errors.New("для создания TUN требуется CAP_NET_ADMIN (см. README)")
	}
	req, err := unix.NewIfreq(name)
	if err != nil {
		return nil, netip.Addr{}, err
	}
	req.SetUint16(unix.IFF_TUN | unix.IFF_NO_PI | unix.IFF_TUN_EXCL)
	// A TUN fd becomes pollable only after TUNSETIFF. Register it with Go's
	// poller afterwards, so Close interrupts Read without racing fd reuse.
	fd, err := unix.Open("/dev/net/tun", unix.O_RDWR|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, netip.Addr{}, os.NewSyscallError("/dev/net/tun", err)
	}
	if err := unix.IoctlIfreq(fd, unix.TUNSETIFF, req); err != nil {
		unix.Close(fd)
		return nil, netip.Addr{}, fmt.Errorf("создание TUN: %w", err)
	}
	f := os.NewFile(uintptr(fd), "/dev/net/tun")
	fail := func(step string, err error) (Dev, netip.Addr, error) {
		f.Close()
		return nil, netip.Addr{}, fmt.Errorf("%s: %w", step, err)
	}
	link, err := netlink.LinkByName(req.Name())
	if err != nil {
		return fail("поиск TUN", err)
	}
	if err := netlink.LinkSetMTU(link, 1420); err != nil {
		return fail("MTU", err)
	}
	addr := &netlink.Addr{IPNet: &net.IPNet{IP: tunAddr.Addr().AsSlice(), Mask: net.CIDRMask(tunAddr.Bits(), 32)}}
	if err := netlink.AddrAdd(link, addr); err != nil {
		return fail("адрес TUN", err)
	}
	if err := netlink.LinkSetUp(link); err != nil {
		return fail("включение TUN", err)
	}
	d := &linuxTun{file: f, index: link.Attrs().Index}
	for _, p := range routes {
		if err := d.AddRoute(p); err != nil {
			return fail("маршрут "+p.String(), err)
		}
	}
	if len(dns) > 0 {
		if err := setLinkDNS(d.index, dns); err != nil {
			return fail("для «Подключений» нужен systemd-resolved с разрешением менять DNS интерфейса", err)
		}
	}
	return d, tunAddr.Addr(), nil
}

// Configure only our transient link; do not write to /etc/resolv.conf.
func setLinkDNS(index int, dns []netip.Addr) error {
	bus, err := dbus.ConnectSystemBus()
	if err != nil {
		return err
	}
	defer bus.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	obj := bus.Object("org.freedesktop.resolve1", "/org/freedesktop/resolve1")
	const manager = "org.freedesktop.resolve1.Manager."
	type server struct {
		Family  int32
		Address []byte
	}
	var servers []server
	for _, ip := range dns {
		if !ip.Is4() {
			return errors.New("ожидался DNS IPv4")
		}
		servers = append(servers, server{unix.AF_INET, ip.AsSlice()})
	}
	if err := obj.CallWithContext(ctx, manager+"SetLinkDNS", dbus.FlagAllowInteractiveAuthorization, int32(index), servers).Err; err != nil {
		return err
	}
	domains := []struct {
		Name      string
		RouteOnly bool
	}{{".", true}}
	return obj.CallWithContext(ctx, manager+"SetLinkDomains", dbus.FlagAllowInteractiveAuthorization, int32(index), domains).Err
}
