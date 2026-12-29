package mods

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/os-vector/wired/vars"
)

const (
	bluetoothStoreDefault = "/data/data/com.anki.victor/persistent/wireos/bluetooth_speakers.json"
	bluetoothMaxSpeakers  = 5
	bluetoothMaxAlias     = 40
)

var bluetoothAddrRe = regexp.MustCompile(`(?i)^([0-9a-f]{2}:){5}[0-9a-f]{2}$`)

type bluetoothSpeaker struct {
	Addr string `json:"addr"`
	Name string `json:"name"`
	// Alias is the user's name for the speaker. Reconnecting refreshes Name only.
	Alias string `json:"alias,omitempty"`
	Last  string `json:"last"`
}

type bluetoothStore struct {
	Autoconnect bool `json:"autoconnect"`
	// Mic lets AI chats listen through the connected device's microphone.
	Mic      bool               `json:"mic"`
	Selected string             `json:"selected"`
	Speakers []bluetoothSpeaker `json:"speakers"`
}

// BluetoothSpeaker manages classic Bluetooth speakers from Bot Settings.
type BluetoothSpeaker struct {
	vars.Modification
	mu     sync.Mutex
	path   string
	ipc    *btIPC
	paused bool
	store  bluetoothStore
}

func NewBluetoothSpeaker() *BluetoothSpeaker {
	return &BluetoothSpeaker{
		path: bluetoothStoreDefault,
		ipc:  newBTIPC(),
		store: bluetoothStore{
			Autoconnect: true,
			Speakers:    []bluetoothSpeaker{},
		},
	}
}

func (m *BluetoothSpeaker) Name() string { return "Bluetooth" }

func (m *BluetoothSpeaker) Description() string {
	return "Scan, save, and reconnect a Bluetooth speaker"
}

func (m *BluetoothSpeaker) Load() error {
	m.mu.Lock()
	_ = m.loadLocked()
	m.mu.Unlock()
	go m.reconnectLoop()
	return nil
}

func bluetoothNormalizeAddr(addr string) string {
	return strings.ToLower(strings.TrimSpace(addr))
}

func bluetoothValidAddr(addr string) bool {
	return bluetoothAddrRe.MatchString(bluetoothNormalizeAddr(addr))
}

func (m *BluetoothSpeaker) loadLocked() error {
	data, err := os.ReadFile(m.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var store bluetoothStore
	if err := json.Unmarshal(data, &store); err != nil {
		return err
	}
	if store.Speakers == nil {
		store.Speakers = []bluetoothSpeaker{}
	}
	store.Selected = bluetoothNormalizeAddr(store.Selected)
	m.store = store
	return nil
}

func (m *BluetoothSpeaker) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(m.path), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(m.store, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(m.path, append(data, '\n'), 0644)
}

func (m *BluetoothSpeaker) rememberLocked(addr, name string) error {
	addr = bluetoothNormalizeAddr(addr)
	now := time.Now().Format(time.RFC3339)
	for i := range m.store.Speakers {
		if m.store.Speakers[i].Addr == addr {
			if name != "" {
				m.store.Speakers[i].Name = name
			}
			m.store.Speakers[i].Last = now
			m.store.Selected = addr
			return m.saveLocked()
		}
	}
	if len(m.store.Speakers) >= bluetoothMaxSpeakers {
		return errBluetoothFull
	}
	if name == "" {
		name = addr
	}
	m.store.Speakers = append(m.store.Speakers, bluetoothSpeaker{Addr: addr, Name: name, Last: now})
	m.store.Selected = addr
	return m.saveLocked()
}

var errBluetoothFull = errors.New("toi da 5 loa")

func (m *BluetoothSpeaker) forgetLocked(addr string) error {
	addr = bluetoothNormalizeAddr(addr)
	kept := m.store.Speakers[:0]
	for _, sp := range m.store.Speakers {
		if sp.Addr != addr {
			kept = append(kept, sp)
		}
	}
	m.store.Speakers = kept
	if m.store.Selected == addr {
		m.store.Selected = ""
	}
	return m.saveLocked()
}

var (
	errBluetoothUnknown = errors.New("khong co loa nay")
	errBluetoothAlias   = errors.New("ten loa qua dai")
	errBluetoothDup     = errors.New("ten loa da dung")
)

func bluetoothCleanAlias(alias string) string {
	alias = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, alias)
	return strings.Join(strings.Fields(alias), " ")
}

// renameLocked sets the user's name for a saved speaker. Empty clears it.
func (m *BluetoothSpeaker) renameLocked(addr, alias string) error {
	addr = bluetoothNormalizeAddr(addr)
	alias = bluetoothCleanAlias(alias)
	if utf8.RuneCountInString(alias) > bluetoothMaxAlias {
		return errBluetoothAlias
	}
	idx := -1
	for i, sp := range m.store.Speakers {
		if sp.Addr == addr {
			idx = i
			continue
		}
		if alias != "" && strings.EqualFold(sp.Alias, alias) {
			return errBluetoothDup
		}
	}
	if idx < 0 {
		return errBluetoothUnknown
	}
	m.store.Speakers[idx].Alias = alias
	return m.saveLocked()
}

func (m *BluetoothSpeaker) nameFor(addr string, found []btFoundDevice) string {
	addr = bluetoothNormalizeAddr(addr)
	for _, d := range found {
		if bluetoothNormalizeAddr(d.Addr) == addr && d.Name != "" {
			return d.Name
		}
	}
	for _, sp := range m.store.Speakers {
		if sp.Addr == addr && sp.Name != "" {
			return sp.Name
		}
	}
	return addr
}

func (m *BluetoothSpeaker) HTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	switch {
	case strings.HasSuffix(path, "/status"):
		m.writeStatus(w)
	case strings.HasSuffix(path, "/scan"):
		m.handleScan(w)
	case strings.HasSuffix(path, "/autoconnect"):
		m.handleAutoconnect(w, r)
	case strings.HasSuffix(path, "/mic"):
		m.handleMic(w, r)
	case strings.HasSuffix(path, "/disconnect"):
		m.handleDisconnect(w)
	case strings.HasSuffix(path, "/rename"):
		m.handleRename(w, r)
	case strings.HasSuffix(path, "/forget"):
		m.handleForget(w, r)
	case strings.HasSuffix(path, "/connect"):
		m.handleConnect(w, r)
	default:
		vars.HTTPError(w, r, "unknown endpoint")
	}
}

func (m *BluetoothSpeaker) writeStatus(w http.ResponseWriter) {
	refreshErr := m.ipc.refresh()
	daemon := m.ipc.snapshot()
	daemonOK := refreshErr == nil && m.ipc.available() == nil
	m.mu.Lock()
	store := m.store
	speakers := append([]bluetoothSpeaker(nil), store.Speakers...)
	m.mu.Unlock()
	if speakers == nil {
		speakers = []bluetoothSpeaker{}
	}
	found := daemon.Found
	if found == nil {
		found = []btFoundDevice{}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"ok":          true,
		"daemon":      daemonOK,
		"scanning":    daemon.Scanning,
		"bonding":     daemon.Bonding,
		"connected":   daemon.Connected,
		"address":     daemon.Address,
		"name":        daemon.Name,
		"error":       daemon.Error,
		"autoconnect": store.Autoconnect,
		"mic":         store.Mic,
		"mic_ready":   daemon.Connected && bluetoothMicReady(),
		"selected":    store.Selected,
		"speakers":    speakers,
		"found":       found,
	})
}

func (m *BluetoothSpeaker) handleScan(w http.ResponseWriter) {
	if err := m.ipc.request(btMsgStartClassicScan, nil); err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	m.writeStatus(w)
}

func (m *BluetoothSpeaker) handleConnect(w http.ResponseWriter, r *http.Request) {
	addr := bluetoothNormalizeAddr(r.FormValue("addr"))
	if !bluetoothValidAddr(addr) {
		http.Error(w, "bad address", http.StatusBadRequest)
		return
	}
	_ = m.ipc.refresh()
	daemon := m.ipc.snapshot()
	m.mu.Lock()
	name := m.nameFor(addr, daemon.Found)
	if err := m.rememberLocked(addr, name); err != nil {
		m.mu.Unlock()
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	m.paused = false
	m.mu.Unlock()
	if err := m.ipc.request(btMsgClassicConnect, btAddrPayload(addr)); err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	m.writeStatus(w)
}

func (m *BluetoothSpeaker) handleDisconnect(w http.ResponseWriter) {
	m.mu.Lock()
	m.paused = true
	addr := m.store.Selected
	m.mu.Unlock()
	if err := m.ipc.request(btMsgClassicDisconnect, btAddrPayload(addr)); err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	m.writeStatus(w)
}

func (m *BluetoothSpeaker) handleForget(w http.ResponseWriter, r *http.Request) {
	addr := bluetoothNormalizeAddr(r.FormValue("addr"))
	if !bluetoothValidAddr(addr) {
		http.Error(w, "bad address", http.StatusBadRequest)
		return
	}
	m.mu.Lock()
	err := m.forgetLocked(addr)
	m.mu.Unlock()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := m.ipc.request(btMsgClassicForget, btAddrPayload(addr)); err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	m.writeStatus(w)
}

func (m *BluetoothSpeaker) handleRename(w http.ResponseWriter, r *http.Request) {
	addr := bluetoothNormalizeAddr(r.FormValue("addr"))
	if !bluetoothValidAddr(addr) {
		http.Error(w, "bad address", http.StatusBadRequest)
		return
	}
	m.mu.Lock()
	err := m.renameLocked(addr, r.FormValue("name"))
	m.mu.Unlock()
	switch {
	case errors.Is(err, errBluetoothUnknown):
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	case errors.Is(err, errBluetoothAlias), errors.Is(err, errBluetoothDup):
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	case err != nil:
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	m.writeStatus(w)
}

func (m *BluetoothSpeaker) handleAutoconnect(w http.ResponseWriter, r *http.Request) {
	on := r.FormValue("on") == "1" || strings.EqualFold(r.FormValue("on"), "true")
	m.mu.Lock()
	m.store.Autoconnect = on
	if on {
		m.paused = false
	}
	err := m.saveLocked()
	m.mu.Unlock()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	m.writeStatus(w)
}

func bluetoothMicReady() bool {
	b, err := os.ReadFile("/tmp/wire-bt-mic-ready")
	return err == nil && strings.TrimSpace(string(b)) == "1"
}

func (m *BluetoothSpeaker) handleMic(w http.ResponseWriter, r *http.Request) {
	on := r.FormValue("on") == "1" || strings.EqualFold(r.FormValue("on"), "true")
	m.mu.Lock()
	m.store.Mic = on
	err := m.saveLocked()
	m.mu.Unlock()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	m.writeStatus(w)
}

func (m *BluetoothSpeaker) reconnectLoop() {
	time.Sleep(8 * time.Second)
	for {
		m.tryAutoconnect()
		time.Sleep(20 * time.Second)
	}
}

func (m *BluetoothSpeaker) tryAutoconnect() {
	m.mu.Lock()
	enabled := m.store.Autoconnect && !m.paused && m.store.Selected != ""
	addr := m.store.Selected
	m.mu.Unlock()
	if !enabled || !bluetoothValidAddr(addr) {
		return
	}
	if err := m.ipc.refresh(); err != nil {
		return
	}
	st := m.ipc.snapshot()
	if st.Connected && bluetoothNormalizeAddr(st.Address) == addr {
		return
	}
	if st.Bonding || st.Scanning {
		return
	}
	_ = m.ipc.request(btMsgClassicConnect, btAddrPayload(addr))
}
