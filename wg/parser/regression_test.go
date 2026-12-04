package parser

import (
	"reflect"
	"testing"
)

// A config rewrite must preserve every peer and repeated address field, even
// when hand-edited input contains malformed values or Windows line endings.
func TestParseConfigRepeatedFieldsAndPeerIsolation(t *testing.T) {
	input := "ignored = before-section\r\n" +
		"[Interface]\r\n" +
		" privateKEY = private== # trailing comment\r\n" +
		"Address = 10.0.0.1/24, invalid, fd00::1/64\r\n" +
		"Address = 192.168.1.1/24\r\n" +
		"DNS = 1.1.1.1, invalid\r\n" +
		"DNS = 2606:4700:4700::1111\r\n" +
		"ListenPort = 51820\r\nListenPort = invalid\r\n" +
		"MTU = 1420\r\nMTU = invalid\r\n" +
		"SaveConfig = TRUE\r\nTable = off\r\n" +
		"PreUp = command --value=a=b\r\nPreDown = cleanup\r\n" +
		"[Peer] # first peer\r\n" +
		"PublicKey = public==\r\nPresharedKey = shared==\r\n" +
		"AllowedIPs = 10.0.0.2/32, invalid\r\n" +
		"AllowedIPs = fd00::2/128\r\n" +
		"Endpoint = [2001:db8::1]:51820\r\n" +
		"PersistentKeepalive = 25\r\nPersistentKeepalive = invalid\r\n" +
		"[Peer]\r\nPublicKey = second==\r\n" +
		"AllowedIPs = 10.0.0.3/32\r\nmalformed line\r\nUnknown = ignored"
	want := New()
	want.Interface = Interface{
		PrivateKey: "private==", Addresses: Addresses{"10.0.0.1/24", "fd00::1/64", "192.168.1.1/24"},
		DNS: Addresses{"1.1.1.1", "2606:4700:4700::1111"}, ListenPort: 51820, MTU: 1420,
		SaveConfig: true, Table: "off", PreUp: "command --value=a=b", PreDown: "cleanup",
	}
	want.Peers = []Peer{
		{Comment: "first peer", PublicKey: "public==", PresharedKey: "shared==",
			AllowedIPs: Addresses{"10.0.0.2/32", "fd00::2/128"}, Endpoint: "[2001:db8::1]:51820", PersistentKeepAlive: 25},
		{PublicKey: "second==", AllowedIPs: Addresses{"10.0.0.3/32"}, PersistentKeepAlive: -1},
	}
	got, err := ParseConfig(writeTestConfig(t, input))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parsed config = %#v, want %#v", got, want)
	}
	rewritten, err := ParseConfig(writeTestConfig(t, got.String()))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(rewritten, want) {
		t.Fatalf("rewritten config = %#v, want %#v", rewritten, want)
	}
}

func TestParseConfigInvalidNumbersPreserveDefaults(t *testing.T) {
	config, err := ParseConfig(writeTestConfig(t, `[Interface]
ListenPort = invalid
MTU = 99999999999999999999999999999999
[Peer]
PersistentKeepalive = invalid
[Peer]
PersistentKeepalive = 0
`))
	if err != nil {
		t.Fatal(err)
	}
	if config.Interface.ListenPort != -1 || config.Interface.MTU != -1 {
		t.Fatalf("invalid interface numbers replaced defaults: %#v", config.Interface)
	}
	if len(config.Peers) != 2 {
		t.Fatalf("peer count = %d, want 2", len(config.Peers))
	}
	if config.Peers[0].PersistentKeepAlive != -1 || config.Peers[1].PersistentKeepAlive != 0 {
		t.Fatalf("invalid and explicit-zero keepalives not distinguished: %#v", config.Peers)
	}
}
