package wnet

import (
	"net"
	"testing"
	"time"

	"golang.org/x/net/ipv4"
)

func TestTTLIsPerDatagram(t *testing.T) {
	receiver, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer receiver.Close()
	conn := ipv4.NewPacketConn(receiver)
	if err := conn.SetControlMessage(ipv4.FlagTTL, true); err != nil {
		t.Fatal(err)
	}
	sender, err := ListenUDP(0, false)
	if err != nil {
		t.Fatal(err)
	}
	defer sender.Close()
	if err := ipv4.NewPacketConn(sender).SetTTL(47); err != nil {
		t.Fatal(err)
	}
	dst := receiver.LocalAddr().(*net.UDPAddr).AddrPort()
	if err := SendWithTTL(sender, []byte{1}, dst, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := sender.WriteToUDPAddrPort([]byte{2}, dst); err != nil {
		t.Fatal(err)
	}
	receiver.SetReadDeadline(time.Now().Add(time.Second))
	for _, want := range []int{3, 47} {
		_, cm, _, err := conn.ReadFrom(make([]byte, 8))
		if err != nil {
			t.Fatal(err)
		}
		if cm == nil || cm.TTL != want {
			t.Fatalf("expected TTL %d, got %v", want, cm)
		}
	}
}
