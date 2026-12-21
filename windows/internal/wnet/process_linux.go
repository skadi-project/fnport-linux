package wnet

import (
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"
)

func processNameKey(s string) string { return strings.ToLower(s) }

func procDir(pid uint32) string { return "/proc/" + strconv.FormatUint(uint64(pid), 10) }

// Use the executable basename, not comm (truncated) or the command line.
func processExecutable(pid uint32) (string, error) {
	path, err := os.Readlink(procDir(pid) + "/exe")
	if err != nil {
		return "", err
	}
	name := filepath.Base(strings.TrimSuffix(path, " (deleted)"))
	if strings.ContainsAny(name, "\r\n") {
		return "", ErrOwnerNotFound
	}
	return name, nil
}

func userProcesses() ([]uint32, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	uid := uint32(os.Geteuid())
	var pids []uint32
	for _, entry := range entries {
		pid, err := strconv.ParseUint(entry.Name(), 10, 32)
		if err != nil || !entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err == nil && info.Sys().(*syscall.Stat_t).Uid == uid {
			pids = append(pids, uint32(pid))
		}
	}
	return pids, nil
}

func processSnapshot() (map[uint32]string, error) {
	pids, err := userProcesses()
	if err != nil {
		return nil, err
	}
	names := make(map[uint32]string)
	for _, pid := range pids {
		if name, err := processExecutable(pid); err == nil {
			names[pid] = name
		}
	}
	return names, nil
}

// Convert Linux TCP states to the MIB values used by the shared tuple matcher.
// In particular the local client is still in SYN_SENT when the TUN sees a SYN.
var linuxTCPState = [...]uint32{0, 5, 3, 4, 6, 7, 11, 1, 8, 10, 2, 9, 4}

func readProcessRows(proto uint8) ([]processRow, error) {
	dump := netlink.SocketDiagTCP
	switch proto {
	case unix.IPPROTO_TCP:
	case unix.IPPROTO_UDP:
		dump = netlink.SocketDiagUDP
	default:
		return nil, ErrProcessUnsupported
	}
	var rows []processRow
	uid := uint32(os.Geteuid())
	// Retain inaccessible sockets as unknown owners. A wildcard from another
	// user can otherwise incorrectly select a competing SO_REUSEPORT socket.
	wanted := make(map[string]int)
	for _, family := range []uint8{unix.AF_INET, unix.AF_INET6} {
		sockets, err := dump(family)
		if family == unix.AF_INET6 && errors.Is(err, unix.EAFNOSUPPORT) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, s := range sockets {
			if s.INode == 0 || s.ID.SourcePort == 0 {
				continue
			}
			local, ok := netip.AddrFromSlice(s.ID.Source)
			if !ok {
				continue
			}
			r := processRow{proto: proto, local: netip.AddrPortFrom(local.Unmap(), s.ID.SourcePort)}
			if proto == unix.IPPROTO_TCP && int(s.State) < len(linuxTCPState) {
				r.state = linuxTCPState[s.State]
			}
			if remote, ok := netip.AddrFromSlice(s.ID.Destination); ok && s.ID.DestinationPort != 0 {
				r.remote = netip.AddrPortFrom(remote.Unmap(), s.ID.DestinationPort)
			}
			if s.UID == uid {
				wanted["socket:["+strconv.FormatUint(uint64(s.INode), 10)+"]"] = len(rows)
			}
			rows = append(rows, r)
		}
	}
	if len(wanted) == 0 {
		return rows, nil
	}
	pids, err := userProcesses()
	if err != nil {
		return nil, err
	}
	for _, pid := range pids {
		dir := procDir(pid) + "/fd/"
		fds, err := os.ReadDir(dir)
		if err != nil {
			continue // exited or access denied
		}
		for _, fd := range fds {
			target, err := os.Readlink(dir + fd.Name())
			i, ok := wanted[target]
			if err != nil || !ok {
				continue
			}
			if rows[i].pid != 0 && rows[i].pid != pid {
				// A socket inherited by another process has no unique owner.
				rows[i].pid = 0
				delete(wanted, target)
			} else {
				rows[i].pid = pid
			}
		}
	}
	return rows, nil
}
