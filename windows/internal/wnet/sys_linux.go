package wnet

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"
)

var PhysIndex uint32
var PhysAddr netip.Addr

type IfaceInfo struct {
	Index       uint32
	Addr        netip.Addr
	Alias, Desc string
	Tunnel      bool
}

func ifaceInfo(link netlink.Link, ip netip.Addr) IfaceInfo {
	a := link.Attrs()
	info := IfaceInfo{Index: uint32(a.Index), Alias: a.Name, Desc: ip.String(), Addr: ip}
	switch link.Type() {
	case "tuntap", "tun", "wireguard", "ipip", "gre", "xfrm":
		info.Tunnel = true
	}
	return info
}

func Interfaces() []IfaceInfo {
	var out []IfaceInfo
	links, _ := netlink.LinkList()
	for _, link := range links {
		a := link.Attrs()
		if a.Flags&(net.FlagUp|net.FlagLoopback) != net.FlagUp || strings.HasPrefix(a.Name, "fnport") {
			continue
		}
		addrs, _ := netlink.AddrList(link, netlink.FAMILY_V4)
		for _, addr := range addrs {
			if ip, ok := netip.AddrFromSlice(addr.IP.To4()); ok && ip.IsGlobalUnicast() {
				out = append(out, ifaceInfo(link, ip))
				break
			}
		}
	}
	return out
}

func RouteInterface(dst netip.Addr) (IfaceInfo, error) {
	routes, err := netlink.RouteGet(dst.AsSlice())
	if err != nil {
		return IfaceInfo{}, err
	}
	for _, r := range routes {
		ip, ok := netip.AddrFromSlice(r.Src.To4())
		if !ok || !ip.IsGlobalUnicast() {
			continue
		}
		link, err := netlink.LinkByIndex(r.LinkIndex)
		if err != nil {
			return IfaceInfo{}, err
		}
		return ifaceInfo(link, ip), nil
	}
	return IfaceInfo{}, fmt.Errorf("нет маршрута IPv4 к %s", dst)
}

// A source address alone does not override Linux's longest-prefix lookup.
// Fail closed if the selected device disappears: never feed the relay into itself.
func bindPhysical(_, _ string, rc syscall.RawConn) error {
	if PhysIndex == 0 {
		return nil
	}
	var bindErr error
	err := rc.Control(func(fd uintptr) {
		bindErr = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_BINDTOIFINDEX, int(PhysIndex))
	})
	if err != nil {
		return err
	}
	return os.NewSyscallError("SO_BINDTOIFINDEX", bindErr)
}

func ListenUDP(port int, physical bool) (*net.UDPConn, error) {
	var lc net.ListenConfig
	host := "0.0.0.0"
	if physical {
		lc.Control = bindPhysical
		if PhysAddr.Is4() {
			host = PhysAddr.String()
		}
	}
	pc, err := lc.ListenPacket(context.Background(), "udp4", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return nil, err
	}
	c := pc.(*net.UDPConn)
	if physical {
		rememberUDP(c)
	}
	return c, nil
}

func DialTCP(ctx context.Context, dst netip.AddrPort) (net.Conn, error) {
	d := net.Dialer{Control: bindPhysical, Timeout: 10 * time.Second}
	if PhysAddr.Is4() {
		d.LocalAddr = &net.TCPAddr{IP: PhysAddr.AsSlice()}
	}
	return d.DialContext(ctx, "tcp4", dst.String())
}

func DialUDP(ctx context.Context, dst netip.AddrPort) (net.Conn, error) {
	d := net.Dialer{Control: bindPhysical, Timeout: 5 * time.Second}
	if PhysAddr.Is4() {
		d.LocalAddr = &net.UDPAddr{IP: PhysAddr.AsSlice()}
	}
	c, err := d.DialContext(ctx, "udp4", dst.String())
	if err == nil {
		rememberUDP(c.(*net.UDPConn))
	}
	return c, err
}

func PhysicalDNS() []netip.Addr {
	var out []netip.Addr
	for _, path := range []string{"/run/systemd/resolve/resolv.conf", "/etc/resolv.conf"} {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 || fields[0] != "nameserver" {
				continue
			}
			ip, _ := netip.ParseAddr(fields[1])
			if ip.Is4() && ip.IsGlobalUnicast() && ip != TunDNSAddr {
				out = append(out, ip)
			}
		}
		if len(out) > 0 {
			break
		}
	}
	return append(out, netip.MustParseAddr("77.88.8.8"), netip.MustParseAddr("8.8.8.8"))
}

// IP_TTL ancillary data applies only to this datagram, even with concurrent writes.
func SendWithTTL(c *net.UDPConn, b []byte, dst netip.AddrPort, ttl int) error {
	if ttl < 1 || ttl > 255 {
		return unix.EINVAL
	}
	oob := make([]byte, unix.CmsgSpace(4))
	h := (*unix.Cmsghdr)(unsafe.Pointer(&oob[0]))
	h.Level, h.Type = unix.IPPROTO_IP, unix.IP_TTL
	h.SetLen(unix.CmsgLen(4))
	binary.NativeEndian.PutUint32(oob[unix.CmsgLen(0):], uint32(ttl))
	_, _, err := c.WriteMsgUDPAddrPort(b, oob, dst)
	return err
}

func IsElevated() bool {
	h := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	var caps [2]unix.CapUserData
	return unix.Capget(&h, &caps[0]) == nil && caps[0].Effective&(1<<unix.CAP_NET_ADMIN) != 0
}

func RelaunchElevated() bool { return false }
func ConsoleUTF8()           {}
func SetTimerHighRes(bool)   {}
