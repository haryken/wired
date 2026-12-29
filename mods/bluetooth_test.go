package mods

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBluetoothValidAddr(t *testing.T) {
	if !bluetoothValidAddr("AA:BB:CC:DD:EE:FF") {
		t.Fatal("expected valid address")
	}
	if bluetoothValidAddr("not-an-address") || bluetoothValidAddr("aa:bb:cc:dd:ee") {
		t.Fatal("expected invalid address")
	}
}

func TestBluetoothStoreRoundTripAndCap(t *testing.T) {
	dir := t.TempDir()
	m := NewBluetoothSpeaker()
	m.path = filepath.Join(dir, "bluetooth_speakers.json")
	m.store = bluetoothStore{Autoconnect: true, Speakers: []bluetoothSpeaker{}}

	for i, addr := range []string{
		"00:11:22:33:44:01",
		"00:11:22:33:44:02",
		"00:11:22:33:44:03",
		"00:11:22:33:44:04",
		"00:11:22:33:44:05",
	} {
		if err := m.rememberLocked(addr, "Loa"); err != nil {
			t.Fatalf("save %d: %v", i, err)
		}
	}
	if err := m.rememberLocked("00:11:22:33:44:06", "Them"); err == nil {
		t.Fatal("expected speaker cap")
	}
	if err := m.forgetLocked("00:11:22:33:44:01"); err != nil {
		t.Fatal(err)
	}
	if m.store.Selected != "00:11:22:33:44:05" {
		t.Fatalf("selected = %s", m.store.Selected)
	}

	loaded := NewBluetoothSpeaker()
	loaded.path = m.path
	if err := loaded.loadLocked(); err != nil {
		t.Fatal(err)
	}
	if len(loaded.store.Speakers) != 4 || loaded.store.Selected != "00:11:22:33:44:05" {
		t.Fatalf("loaded %+v", loaded.store)
	}
	if _, err := os.Stat(m.path); err != nil {
		t.Fatal(err)
	}
}

func TestBluetoothRenameSurvivesReconnect(t *testing.T) {
	m := NewBluetoothSpeaker()
	m.path = filepath.Join(t.TempDir(), "bluetooth_speakers.json")
	m.store = bluetoothStore{Speakers: []bluetoothSpeaker{}}
	a, b := "00:11:22:33:44:01", "00:11:22:33:44:02"
	_ = m.rememberLocked(a, "soundcore")
	_ = m.rememberLocked(b, "JBL")

	if err := m.renameLocked(a, "  Tai nghe   của Linh "); err != nil {
		t.Fatal(err)
	}
	if err := m.rememberLocked(a, "soundcore R50i"); err != nil {
		t.Fatal(err)
	}
	if err := m.renameLocked(b, "tai nghe của linh"); err != errBluetoothDup {
		t.Fatalf("duplicate alias err = %v", err)
	}
	if err := m.renameLocked("00:11:22:33:44:09", "x"); err != errBluetoothUnknown {
		t.Fatalf("unknown addr err = %v", err)
	}

	loaded := NewBluetoothSpeaker()
	loaded.path = m.path
	if err := loaded.loadLocked(); err != nil {
		t.Fatal(err)
	}
	got := loaded.store.Speakers[0]
	if got.Alias != "Tai nghe của Linh" || got.Name != "soundcore R50i" {
		t.Fatalf("loaded %+v", got)
	}
	if err := loaded.renameLocked(a, ""); err != nil || loaded.store.Speakers[0].Alias != "" {
		t.Fatalf("clear alias err = %v", err)
	}
}

func TestBluetoothIPCPackHeader(t *testing.T) {
	frame := btPack(btMsgClassicConnect, btAddrPayload("aa:bb:cc:dd:ee:ff"))
	if len(frame) != btHeaderSize+btAddressSize {
		t.Fatalf("frame len %d", len(frame))
	}
	if string(frame[0:4]) != "ipcf" {
		t.Fatal("bad magic")
	}
}

func TestBluetoothMicDefaultsOffAndPersists(t *testing.T) {
	m := NewBluetoothSpeaker()
	m.path = filepath.Join(t.TempDir(), "bluetooth_speakers.json")
	if m.store.Mic {
		t.Fatal("mic should default to off")
	}
	m.store.Mic = true
	if err := m.saveLocked(); err != nil {
		t.Fatal(err)
	}
	loaded := NewBluetoothSpeaker()
	loaded.path = m.path
	if err := loaded.loadLocked(); err != nil {
		t.Fatal(err)
	}
	if !loaded.store.Mic {
		t.Fatal("mic setting was not saved")
	}
}
