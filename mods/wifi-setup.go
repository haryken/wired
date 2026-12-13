package mods

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/os-vector/wired/vars"
)

const (
	wifiConnmanConfig   = "/data/lib/connman/wireos-wifi.config"
	wifiSetupAPFlag     = "/run/wireos-setup-ap"
	wifiConnmanStateDir = "/data/lib/connman"
	wifiOpenAPIP        = "192.168.4.1"
	wifiSetupAPBin      = "/usr/bin/vic-setup-ap"
	wifiScanCache       = "/data/wired/wifi-scan.json"
	wifiScanCacheLegacy = "/data/lib/connman/wireos-wifi-scan.json"
	wifiScanCacheRun    = "/run/wireos-wifi-scan.json"
	wifiPreferBleFlag   = "/run/wireos-prefer-ble"
	wifiPendingFile     = "/run/wireos-wifi-pending.json"
	wifiTryingFlag      = "/run/wireos-wifi-trying"
	wifiBusyFile        = "/run/wireos-wifi-busy"
	wifiHoldAPFlag      = "/run/wireos-wifi-hold-ap"
	wifiLastErrorFile   = "/run/wireos-wifi-last-error"
	wifiForceAPFlag     = "/run/wireos-force-ap"
	wifiBootWaitFlag    = "/run/wireos-wifi-boot-wait"
	wifiSetupModeFile   = "/data/wired/wifi-setup-mode"
	// Survives Clear User Data (/data wipe). /persist lives on rootfs — often RO
	// unless remounted; prefer /run then /data for live reads.
	wifiSetupModePersist = "/persist/wired/wifi-setup-mode"
	wifiSetupModeRun     = "/run/wireos-wifi-setup-mode"
	wifiFaceFile         = "/run/wireos-wifi-face"
	wifiTraceFile        = "/run/wireos-wifi-trace.log"
	wifiJoinTimeout      = 28 * time.Second
	wifiLanTryTimeout    = 22 * time.Second
	// Assoc is usually quick; DHCP after open-AP teardown can take 45–75s.
	wifiHotspotJoinTimeout = 75 * time.Second
	wifiAckHold            = 300 * time.Millisecond
	wifiSavedGrace         = 120 * time.Second
	wifiAssocDhcpGrace     = 75 * time.Second
	wifiFaceHold           = 8 * time.Second
)

type wifiPhase string

const (
	wifiPhaseIdle     wifiPhase = "idle"
	wifiPhaseAccepted wifiPhase = "accepted"
	wifiPhaseTrying   wifiPhase = "trying"
	wifiPhaseOK       wifiPhase = "ok"
	wifiPhaseFail     wifiPhase = "fail"
)

type wifiCreds struct {
	SSID   string
	Pass   string
	Hidden bool
}

// WifiSetup is the on-robot hotspot + captive portal (ConnMan tethering).
type WifiSetup struct {
	vars.Modification
	mu          sync.Mutex
	phase       wifiPhase
	lastErr     string
	attemptSSID string
	restoreAP   bool
	fromHotspot bool
	prevSSID    string
	prevSvc     string
	uiSource    string
	faceSeq     int
}

func NewWifiSetup() *WifiSetup {
	return &WifiSetup{}
}

func (m *WifiSetup) Name() string { return "WifiSetup" }

func (m *WifiSetup) Description() string {
	return "Setup hotspot + WiFi portal when the robot has no home network."
}

func (m *WifiSetup) Load() error {
	m.phase = wifiPhaseIdle
	if b, err := os.ReadFile(wifiLastErrorFile); err == nil {
		m.phase = wifiPhaseFail
		m.lastErr = strings.TrimSpace(string(b))
	}
	_ = os.Remove(wifiFaceFile)
	syncRuntimeWifiModeFlags()
	go func() {
		time.Sleep(2 * time.Second)
		clearStaleWifiJoinFlags()
		time.Sleep(13 * time.Second)
		clearStaleWifiJoinFlags()
	}()
	http.HandleFunc("/wifi", m.servePage)
	http.HandleFunc("/wifi/", m.servePage)
	http.HandleFunc("/generate_204", m.captiveProbe)
	http.HandleFunc("/gen_204", m.captiveProbe)
	http.HandleFunc("/hotspot-detect.html", m.captiveProbe)
	http.HandleFunc("/library/test/success.html", m.captiveProbe)
	http.HandleFunc("/canonical.html", m.captiveProbe)
	http.HandleFunc("/ncsi.txt", m.captiveProbe)
	http.HandleFunc("/connecttest.txt", m.captiveProbe)
	http.HandleFunc("/success.txt", m.captiveProbe)
	http.HandleFunc("/kindle-wifi/wifiredirect.html", m.captiveProbe)
	// Extra Xiaozhi / OS captive paths
	http.HandleFunc("/fwlink/", m.captiveProbe)
	http.HandleFunc("/mobile/status.php", m.captiveProbe)
	http.HandleFunc("/check_network_status.txt", m.captiveProbe)
	http.HandleFunc("/connectivity-check.html", m.captiveProbe)
	http.HandleFunc("/portal.html", m.captiveProbe)
	go captiveDNSWatch()
	return nil
}

func preferBleWifi() bool {
	// Default BLE when unset. Do not let a stale prefer-ble flag override
	// an explicit hotspot in /run or /data.
	return persistedWifiSetupMode() != "hotspot"
}

func readWifiSetupModeFile(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	s := strings.TrimSpace(string(b))
	if s == "ble" || s == "hotspot" {
		return s
	}
	return ""
}

// persistedWifiSetupMode returns "ble", "hotspot", or "" if never set.
// Order: /run (face/web immediate) → /data (always writable) → /persist
// (survives Clear; may be stale while rootfs is RO).
func persistedWifiSetupMode() string {
	for _, p := range []string{wifiSetupModeRun, wifiSetupModeFile, wifiSetupModePersist} {
		if s := readWifiSetupModeFile(p); s != "" {
			return s
		}
	}
	return ""
}

func remountRootRw() {
	_ = exec.Command("mount", "-o", "rw,remount", "/").Run()
}

func remountRootRo() {
	_ = exec.Command("mount", "-o", "ro,remount", "/").Run()
}

func persistWifiSetupMode(mode string) {
	if mode != "ble" && mode != "hotspot" {
		mode = "ble"
	}
	body := []byte(mode + "\n")
	// World-writable so vic-anim (engine) can stamp /run before curl returns.
	_ = os.WriteFile(wifiSetupModeRun, body, 0666)
	_ = os.Chmod(wifiSetupModeRun, 0666)
	_ = os.MkdirAll("/data/wired", 0755)
	_ = os.WriteFile(wifiSetupModeFile, body, 0644)
	// /persist is on rootfs; remount rw so mode survives Clear User Data.
	remountRootRw()
	_ = os.MkdirAll("/persist/wired", 0755)
	if err := os.WriteFile(wifiSetupModePersist, body, 0644); err != nil {
		wifiLog("warn: persist wifi mode write failed: %v", err)
	}
	remountRootRo()
}

// applyWifiSetupMode only persists the requested policy. The isolated
// wireos-hotspot-manager service owns AP start/stop decisions, so normal wired
// request handling never tears down client WiFi or controls ConnMan.
func applyWifiSetupMode(mode string) error {
	mode = strings.TrimSpace(strings.ToLower(mode))
	if mode != "ble" && mode != "hotspot" {
		return fmt.Errorf("mode phải là ble hoặc hotspot")
	}
	persistWifiSetupMode(mode)
	if mode == "ble" {
		_ = os.WriteFile(wifiPreferBleFlag, []byte("1\n"), 0644)
		_ = os.Remove(wifiForceAPFlag)
		_ = os.Remove(wifiBootWaitFlag)
		wifiLog("wifi setup mode → ble (delegated to hotspot manager)")
		return nil
	}
	_ = os.Remove(wifiPreferBleFlag)
	_ = os.Remove(wifiBootWaitFlag)
	_ = os.WriteFile(wifiForceAPFlag, []byte("1\n"), 0644)
	wifiLog("wifi setup mode → hotspot (delegated to hotspot manager)")
	return nil
}

func syncRuntimeWifiModeFlags() {
	mode := persistedWifiSetupMode()
	if mode == "" {
		// Migrate legacy /data-only file into persist on first boot of this build.
		if b, err := os.ReadFile(wifiSetupModeFile); err == nil {
			s := strings.TrimSpace(string(b))
			if s == "ble" || s == "hotspot" {
				persistWifiSetupMode(s)
				mode = s
			}
		}
	} else {
		// Keep /data mirror in sync after Clear User Data remakes empty /data.
		_ = os.MkdirAll("/data/wired", 0755)
		_ = os.WriteFile(wifiSetupModeFile, []byte(mode+"\n"), 0644)
	}
	if mode == "ble" || mode == "hotspot" {
		// vic-anim is a realtime process: give it a tmpfs mirror so it never
		// needs to read flash-backed /data or /persist while rendering.
		_ = os.WriteFile(wifiSetupModeRun, []byte(mode+"\n"), 0666)
		_ = os.Chmod(wifiSetupModeRun, 0666)
	}
	if mode == "ble" {
		_ = os.WriteFile(wifiPreferBleFlag, []byte("1\n"), 0644)
		_ = os.Remove(wifiForceAPFlag)
		return
	}
	_ = os.Remove(wifiPreferBleFlag)
}

func forceSetupAP() bool {
	_, err := os.Stat(wifiForceAPFlag)
	return err == nil
}

func startSetupAP(ssid string) error {
	out, err := exec.Command(wifiSetupAPBin, "on", ssid).CombinedOutput()
	msg := bytesTrim(out)
	if err == nil {
		wifiLog("vic-setup-ap on ssid=%s ok %s", ssid, msg)
		ensureAPReachable()
		ensureCaptiveDNS()
		return nil
	}
	out2, err2 := exec.Command("/anki/bin/vic-setup-ap", "on", ssid).CombinedOutput()
	msg2 := bytesTrim(out2)
	if err2 == nil {
		wifiLog("vic-setup-ap on (anki) ssid=%s ok %s", ssid, msg2)
		ensureAPReachable()
		ensureCaptiveDNS()
		return nil
	}
	return fmt.Errorf("usr=%v %s; anki=%v %s", err, msg, err2, msg2)
}

// ensureAPReachable re-opens DHCP/:80 holes if iptables was reloaded after
// vic-setup-ap, and logs when the AP flag/IP are missing.
func ensureAPReachable() {
	if err := exec.Command("iptables", "-C", "INPUT", "-p", "udp", "--dport", "67", "-j", "ACCEPT").Run(); err != nil {
		_ = exec.Command("iptables", "-I", "INPUT", "-p", "udp", "--dport", "67", "-j", "ACCEPT").Run()
		_ = exec.Command("iptables", "-I", "INPUT", "-p", "udp", "--dport", "68", "-j", "ACCEPT").Run()
	}
	if err := exec.Command("iptables", "-C", "INPUT", "-p", "udp", "--dport", "53", "-j", "ACCEPT").Run(); err != nil {
		_ = exec.Command("iptables", "-I", "INPUT", "-p", "udp", "--dport", "53", "-j", "ACCEPT").Run()
		_ = exec.Command("iptables", "-I", "INPUT", "-p", "tcp", "--dport", "53", "-j", "ACCEPT").Run()
	}
	if err := exec.Command("iptables", "-C", "INPUT", "-p", "tcp", "--dport", "80", "-j", "ACCEPT").Run(); err != nil {
		_ = exec.Command("iptables", "-I", "INPUT", "-p", "tcp", "--dport", "80", "-j", "ACCEPT").Run()
	}
	if err := exec.Command("iptables", "-C", "INPUT", "-p", "tcp", "--dport", "8080", "-j", "ACCEPT").Run(); err != nil {
		_ = exec.Command("iptables", "-I", "INPUT", "-p", "tcp", "--dport", "8080", "-j", "ACCEPT").Run()
	}
	if !tetheringOn() {
		wifiLog("warn: AP flag/IP missing after vic-setup-ap on")
	}
}

func bytesTrim(b []byte) string {
	return strings.TrimSpace(string(b))
}

// onHomeWifi is true only when wlan0 is associated to a home SSID and has a
// real IPv4 (not AP, not link-local). USB rndis / leftover 169.254 must not
// block the setup hotspot.
//
// Do NOT use iwgetid — it is missing on VicOS (robot log: always online=false
// while associated), which made applyWifiSetupMode("hotspot") raise AP and
// kill home WiFi during deploy verify / web mode changes.
func onHomeWifi() bool {
	if tetheringOn() {
		return false
	}
	ssid := clientSSID()
	if ssid == "" {
		return false
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return false
	}
	for _, iface := range ifaces {
		if iface.Name != "wlan0" {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			ip, _, err := net.ParseCIDR(a.String())
			if err != nil || ip == nil || ip.To4() == nil {
				continue
			}
			if ip.IsLoopback() || ip.IsLinkLocalUnicast() {
				continue
			}
			if ip.String() == wifiOpenAPIP {
				continue
			}
			return true
		}
	}
	return false
}

func hasSavedWifi() bool {
	if _, err := os.Stat(wifiConnmanConfig); err == nil {
		return true
	}
	ents, err := os.ReadDir(wifiConnmanStateDir)
	if err != nil {
		return false
	}
	for _, e := range ents {
		if e.IsDir() && strings.HasPrefix(e.Name(), "wifi") {
			return true
		}
	}
	return false
}

func (m *WifiSetup) HTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case vars.IsEndpoint(r, "status"):
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(m.status())
	case vars.IsEndpoint(r, "scan"):
		nets, err := m.scanNetworks()
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"status":   "error",
				"message":  err.Error(),
				"networks": []wifiNet{},
				"ap":       tetheringOn(),
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"status":   "success",
			"networks": nets,
			"ap":       tetheringOn(),
			"cached":   tetheringOn() && len(nets) > 0,
		})
	case vars.IsEndpoint(r, "connect"):
		ssid := strings.TrimSpace(r.FormValue("ssid"))
		pass := strings.TrimSpace(r.FormValue("password"))
		if pass == "" {
			pass = strings.TrimSpace(r.FormValue("pass"))
		}
		hidden := r.FormValue("hidden") == "1" || r.FormValue("hidden") == "true"
		fromHotspot := requestFromHotspot(r)
		wifiLog("connect from=%q host=%q route=%s ssid=%q", r.FormValue("from"), r.Host, uiSourceName(fromHotspot), ssid)
		if err := m.acceptConnect(ssid, pass, hidden, fromHotspot); err != nil {
			vars.HTTPError(w, r, err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"status":       "success",
			"phase":        "accepted",
			"message":      "accepted",
			"ui":           uiSourceName(fromHotspot),
			"from_hotspot": fromHotspot,
		})
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
	case vars.IsEndpoint(r, "forget"):
		if r.Method != http.MethodPost {
			vars.HTTPError(w, r, "POST required")
			return
		}
		ssid := strings.TrimSpace(r.FormValue("ssid"))
		if err := m.forgetSavedWifi(ssid); err != nil {
			vars.HTTPError(w, r, err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"status":  "success",
			"message": "forgotten",
			"ssid":    ssid,
			"saved":   listSavedWifi(clientSSID()),
		})
	case vars.IsEndpoint(r, "mode"):
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			mode := persistedWifiSetupMode()
			if mode == "" {
				mode = "ble"
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"status":      "success",
				"mode":        mode,
				"ap":          tetheringOn(),
				"prefer_ble":  preferBleWifi(),
				"client_ssid": clientSSID(),
				"online":      onHomeWifi(),
			})
			return
		}
		if r.Method != http.MethodPost {
			vars.HTTPError(w, r, "GET or POST required")
			return
		}
		mode := strings.TrimSpace(r.FormValue("mode"))
		if err := applyWifiSetupMode(mode); err != nil {
			vars.HTTPError(w, r, err.Error())
			return
		}
		outMode := persistedWifiSetupMode()
		if outMode == "" {
			outMode = mode
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"status":      "success",
			"mode":        outMode,
			"ap":          tetheringOn(),
			"prefer_ble":  preferBleWifi(),
			"client_ssid": clientSSID(),
			"online":      onHomeWifi(),
			"message":     "mode applied",
			"ap_deferred": outMode == "hotspot" && onHomeWifi(),
		})
	default:
		vars.HTTPError(w, r, "404 not found")
	}
}

func (m *WifiSetup) status() map[string]interface{} {
	ap := tetheringOn()
	ssid, _ := setupAPCreds()
	m.mu.Lock()
	phase := string(m.phase)
	if phase == "" {
		phase = string(wifiPhaseIdle)
	}
	lastErr := m.lastErr
	attempt := m.attemptSSID
	fromHotspot := m.fromHotspot
	ui := m.uiSource
	m.mu.Unlock()
	if lastErr == "" {
		if b, err := os.ReadFile(wifiLastErrorFile); err == nil {
			lastErr = strings.TrimSpace(string(b))
		}
	}
	if ui == "" {
		ui = uiSourceName(fromHotspot || ap)
	}
	cur := clientSSID()
	mode := persistedWifiSetupMode()
	if mode == "" {
		mode = "ble"
	}
	return map[string]interface{}{
		"ap":           ap,
		"ap_ssid":      ssid,
		"ap_password":  "",
		"ap_open":      true,
		"ap_ip":        setupAPIP(),
		"client_ssid":  cur,
		"saved":        listSavedWifi(cur),
		"ips":          lanIPs(),
		"phase":        phase,
		"last_error":   lastErr,
		"pending_ssid": attempt,
		"ui":           ui,
		"from_hotspot": fromHotspot || ap,
		"mode":         mode,
		"prefer_ble":   preferBleWifi(),
	}
}

func validateWifiCreds(ssid, pass string) error {
	ssid = strings.TrimSpace(ssid)
	if ssid == "" {
		return fmt.Errorf("SSID trống")
	}
	if strings.ContainsAny(ssid, "\n\r\"") || strings.ContainsAny(pass, "\n\r\"") {
		return fmt.Errorf("SSID/mật khẩu chứa ký tự không hợp lệ")
	}
	for _, r := range ssid + pass {
		if r == 0 || (!unicode.IsPrint(r) && !unicode.IsSpace(r)) {
			return fmt.Errorf("SSID/mật khẩu chứa ký tự không hợp lệ")
		}
	}
	if len(pass) > 0 && len(pass) < 8 {
		return fmt.Errorf("mật khẩu WiFi nhà phải từ 8 ký tự")
	}
	return nil
}

func (m *WifiSetup) acceptConnect(ssid, pass string, hidden bool, fromHotspot bool) error {
	ssid = strings.TrimSpace(ssid)
	if err := validateWifiCreds(ssid, pass); err != nil {
		return err
	}
	// Hotspot join only (captive / 192.168.4.1). No LAN/:8080 join path.
	if !fromHotspot {
		return fmt.Errorf("chỉ bắt WiFi qua hotspot: nối WiFi robot (mở, không mật khẩu) rồi mở http://192.168.4.1/wifi")
	}
	if !tetheringOn() {
		return fmt.Errorf("hotspot chưa bật — nối WiFi robot rồi mở http://192.168.4.1/wifi")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.phase == wifiPhaseTrying {
		return fmt.Errorf("robot đang thử WiFi nhà, đợi xong rồi gửi lại")
	}
	m.fromHotspot = true
	m.uiSource = uiSourceName(true)
	m.restoreAP = true
	m.prevSSID = hsClientSSID()
	m.prevSvc = hsServiceID(m.prevSSID)
	m.phase = wifiPhaseAccepted
	m.lastErr = ""
	m.attemptSSID = ssid
	_ = os.Remove(wifiLastErrorFile)
	_ = writeWifiPending(ssid, hidden)
	m.pulseWifiFace("trying", 0)
	creds := wifiCreds{SSID: ssid, Pass: pass, Hidden: hidden}
	prevSSID := m.prevSSID
	prevSvc := m.prevSvc
	go m.tryHomeWifiFromHotspot(creds, prevSSID, prevSvc)
	return nil
}

func wifiLog(format string, args ...interface{}) {
	msg := fmt.Sprintf(format, args...)
	log.Printf("WifiSetup: %s", msg)
	f, err := os.OpenFile(wifiTraceFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(f, "%s %s\n", time.Now().Format(time.RFC3339), msg)
	_ = f.Close()
}

func setWifiBusy(on bool) {
	if on {
		_ = os.WriteFile(wifiBusyFile, []byte("1\n"), 0644)
		return
	}
	_ = os.Remove(wifiBusyFile)
}

func setWifiHoldAP(on bool) {
	if on {
		_ = os.WriteFile(wifiHoldAPFlag, []byte("1\n"), 0644)
		return
	}
	_ = os.Remove(wifiHoldAPFlag)
}

func setWifiFaceState(state string) {
	if state == "" {
		_ = os.Remove(wifiFaceFile)
		return
	}
	_ = os.WriteFile(wifiFaceFile, []byte(state+"\n"), 0644)
}

// pulseWifiFace only publishes state to tmpfs. The matching vic-anim watcher
// performs file I/O on a background thread and the render loop reads an atomic
// byte, so this does not acquire SDK behavior control or block face rendering.
func (m *WifiSetup) pulseWifiFace(state string, hold time.Duration) {
	m.faceSeq++
	seq := m.faceSeq
	setWifiFaceState(state)
	wifiLog("status face overlay %s (hold=%s)", state, hold)
	if hold <= 0 {
		return
	}
	go func() {
		time.Sleep(hold)
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.faceSeq == seq {
			setWifiFaceState("")
		}
	}()
}

func uiSourceName(fromHotspot bool) string {
	if fromHotspot {
		return "hotspot"
	}
	return "lan"
}

func requestFromHotspot(r *http.Request) bool {
	from := strings.ToLower(strings.TrimSpace(r.FormValue("from")))
	if from == "hotspot" {
		return true
	}
	if from == "lan" || from == "web" {
		return false
	}
	host := r.Host
	port := ""
	if i := strings.LastIndex(host, ":"); i >= 0 {
		port = host[i+1:]
		host = host[:i]
	}
	if port == "8080" {
		return false
	}
	if host == wifiOpenAPIP {
		return true
	}
	return tetheringOn()
}

func parseProvisionSSID(cfg []byte) string {
	for _, line := range strings.Split(string(cfg), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Name = ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "Name = "))
		}
		if strings.HasPrefix(line, "Name=") {
			return strings.TrimSpace(strings.TrimPrefix(line, "Name="))
		}
	}
	return ""
}

type savedWifiNet struct {
	SSID   string `json:"ssid"`
	Active bool   `json:"active"`
}

func splitConnmanServiceBlocks(txt string) []string {
	txt = strings.ReplaceAll(txt, "\r\n", "\n")
	parts := strings.Split(txt, "[service_")
	var blocks []string
	for i, p := range parts {
		if i == 0 {
			if strings.TrimSpace(p) != "" && parseProvisionSSID([]byte(p)) != "" {
				blocks = append(blocks, p)
			}
			continue
		}
		blocks = append(blocks, "[service_"+p)
	}
	return blocks
}

func parseProvisionSSIDs(cfg []byte) []string {
	var names []string
	seen := map[string]bool{}
	for _, block := range splitConnmanServiceBlocks(string(cfg)) {
		n := parseProvisionSSID([]byte(block))
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		names = append(names, n)
	}
	return names
}

func listSavedWifi(activeSSID string) []savedWifiNet {
	seen := map[string]bool{}
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		seen[name] = true
	}
	if b, err := os.ReadFile(wifiConnmanConfig); err == nil {
		for _, n := range parseProvisionSSIDs(b) {
			add(n)
		}
	}
	if ents, err := os.ReadDir(wifiConnmanStateDir); err == nil {
		for _, e := range ents {
			if !e.IsDir() || !strings.HasPrefix(e.Name(), "wifi") {
				continue
			}
			b, err := os.ReadFile(filepath.Join(wifiConnmanStateDir, e.Name(), "settings"))
			if err != nil {
				continue
			}
			add(parseProvisionSSID(b))
		}
	}
	if out, err := exec.Command("connmanctl", "services").CombinedOutput(); err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			if !strings.HasPrefix(strings.TrimSpace(line), "*") {
				continue
			}
			name, _ := parseConnmanctlLine(line)
			add(name)
		}
	}
	names := make([]string, 0, len(seen))
	for n := range seen {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool {
		ai, aj := names[i] == activeSSID, names[j] == activeSSID
		if ai != aj {
			return ai
		}
		return strings.ToLower(names[i]) < strings.ToLower(names[j])
	})
	out := make([]savedWifiNet, 0, len(names))
	for _, n := range names {
		out = append(out, savedWifiNet{
			SSID:   n,
			Active: activeSSID != "" && n == activeSSID,
		})
	}
	return out
}

// Drop join flags left over from a crash or wired restart mid-join.
func clearStaleWifiJoinFlags() {
	if _, err := os.Stat(wifiPendingFile); err == nil {
		return
	}
	cur := clientSSID()
	ap := tetheringOn()
	if !wifiJoinInProgress() {
		return
	}
	if cur != "" && !ap {
		_ = os.Remove(wifiTryingFlag)
		setWifiBusy(false)
		setWifiHoldAP(false)
		return
	}
	if ap || cur == "" {
		_ = os.Remove(wifiTryingFlag)
		setWifiBusy(false)
		if ap {
			setWifiHoldAP(false)
		}
	}
}

func removeProvisionSSID(ssid string) error {
	b, err := os.ReadFile(wifiConnmanConfig)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var keep []string
	for _, block := range splitConnmanServiceBlocks(string(b)) {
		if parseProvisionSSID([]byte(block)) == ssid {
			continue
		}
		if s := strings.TrimSpace(block); s != "" {
			keep = append(keep, s)
		}
	}
	if len(keep) == 0 {
		_ = os.Remove(wifiConnmanConfig)
		return nil
	}
	return os.WriteFile(wifiConnmanConfig, []byte(strings.Join(keep, "\n\n")+"\n"), 0600)
}

func removeConnmanDirsNamed(ssid string) {
	ents, err := os.ReadDir(wifiConnmanStateDir)
	if err != nil {
		return
	}
	for _, e := range ents {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "wifi") {
			continue
		}
		dir := filepath.Join(wifiConnmanStateDir, e.Name())
		b, err := os.ReadFile(filepath.Join(dir, "settings"))
		if err != nil {
			continue
		}
		if parseProvisionSSID(b) != ssid {
			continue
		}
		_ = os.RemoveAll(dir)
	}
}

func (m *WifiSetup) forgetSavedWifi(ssid string) error {
	ssid = strings.TrimSpace(ssid)
	if ssid == "" {
		return fmt.Errorf("SSID trống")
	}
	if err := validateWifiCreds(ssid, ""); err != nil {
		return err
	}
	if wifiJoinInProgress() {
		return fmt.Errorf("đang đổi WiFi, thử lại sau")
	}
	m.mu.Lock()
	phase := m.phase
	m.mu.Unlock()
	if phase == wifiPhaseTrying || phase == wifiPhaseAccepted {
		return fmt.Errorf("đang đổi WiFi, thử lại sau")
	}
	cur := clientSSID()
	if cur != "" && cur == ssid {
		return fmt.Errorf("không xóa mạng đang kết nối")
	}
	svc := connmanServiceID(ssid)
	if svc != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		_ = exec.CommandContext(ctx, "connmanctl", "disconnect", svc).Run()
		_ = exec.CommandContext(ctx, "connmanctl", "config", svc, "--remove").Run()
		cancel()
	}
	if err := removeProvisionSSID(ssid); err != nil {
		return err
	}
	removeConnmanDirsNamed(ssid)
	return nil
}

func setAutoConnectNamed(ssid string, on bool) {
	if ssid == "" {
		return
	}
	ents, err := os.ReadDir(wifiConnmanStateDir)
	if err != nil {
		return
	}
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		p := filepath.Join(wifiConnmanStateDir, e.Name(), "settings")
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		txt := string(b)
		if !strings.Contains(txt, "Name = "+ssid) && !strings.Contains(txt, "Name="+ssid) {
			continue
		}
		out := txt
		if on {
			out = strings.ReplaceAll(out, "AutoConnect = false", "AutoConnect = true")
			out = strings.ReplaceAll(out, "AutoConnect=false", "AutoConnect=true")
			if !strings.Contains(strings.ToLower(out), "autoconnect") {
				out += "\nAutoConnect = true\n"
			}
		} else {
			out = strings.ReplaceAll(out, "AutoConnect = true", "AutoConnect = false")
			out = strings.ReplaceAll(out, "AutoConnect=true", "AutoConnect=false")
		}
		_ = os.WriteFile(p, []byte(out), 0600)
	}
}

func wifiJoinInProgress() bool {
	if _, err := os.Stat(wifiTryingFlag); err == nil {
		return true
	}
	if _, err := os.Stat(wifiPendingFile); err == nil {
		return true
	}
	// Hold AP suppress during LAN prev-wifi restore after trying flag cleared.
	if _, err := os.Stat(wifiHoldAPFlag); err == nil {
		return true
	}
	return false
}

func writeWifiPending(ssid string, hidden bool) error {
	b, err := json.Marshal(map[string]interface{}{
		"ssid":   ssid,
		"hidden": hidden,
		"phase":  "accepted",
	})
	if err != nil {
		return err
	}
	return os.WriteFile(wifiPendingFile, b, 0600)
}

func joinedHomeWifi(ssid string) bool {
	got := clientSSID()
	if got == ssid {
		return true
	}
	if tetheringOn() {
		return false
	}
	if got != "" && got != ssid {
		return false
	}
	for _, ip := range lanIPs() {
		if ip == wifiOpenAPIP || strings.HasPrefix(ip, "169.254.") {
			continue
		}
		return true
	}
	return false
}

func (m *WifiSetup) servePage(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		ssid := strings.TrimSpace(r.FormValue("ssid"))
		pass := strings.TrimSpace(r.FormValue("pass"))
		if pass == "" {
			pass = strings.TrimSpace(r.FormValue("password"))
		}
		if r.FormValue("action") == "save" {
			err := saveWifiForNextBoot(ssid, pass, false)
			if err != nil {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(wifiPageHTML(m.status(), "savefail:"+err.Error(), false)))
				return
			}
			http.Redirect(w, r, "/wifi?wifi=saved", http.StatusSeeOther)
			return
		}
		err := m.acceptConnect(ssid, pass, false, requestFromHotspot(r))
		if err != nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(wifiPageHTML(m.status(), err.Error(), false)))
			return
		}
		http.Redirect(w, r, "/wifi?wifi=sent", http.StatusSeeOther)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	savedNote := ""
	if r.URL.Query().Get("wifi") == "saved" {
		savedNote = "saved"
	}
	_, _ = w.Write([]byte(wifiPageHTML(m.status(), savedNote, false)))
}

func (m *WifiSetup) captiveProbe(w http.ResponseWriter, r *http.Request) {
	if tetheringOn() {
		http.Redirect(w, r, "http://"+wifiOpenAPIP+"/", http.StatusFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func captivePortalURL() string {
	return "http://" + wifiOpenAPIP + "/"
}

func isCaptiveProbePath(p string) bool {
	switch {
	case p == "/generate_204", p == "/gen_204",
		p == "/hotspot-detect.html",
		p == "/library/test/success.html",
		p == "/canonical.html",
		p == "/ncsi.txt", p == "/connecttest.txt", p == "/success.txt",
		p == "/kindle-wifi/wifiredirect.html",
		p == "/mobile/status.php",
		p == "/check_network_status.txt",
		p == "/connectivity-check.html",
		p == "/portal.html":
		return true
	case strings.HasPrefix(p, "/generate_204"),
		strings.HasPrefix(p, "/fwlink/"):
		return true
	default:
		return false
	}
}

// WrapCaptive auto-opens the portal like Xiaozhi: OS captive probes and
// DNS-hijacked hostnames get 302 → http://192.168.4.1/ while the open AP is up.
// Do not redirect "/" on our own IP (Safari "too many redirects").
func WrapCaptive(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if tetheringOn() {
			if isCaptiveProbePath(r.URL.Path) {
				http.Redirect(w, r, captivePortalURL(), http.StatusFound)
				return
			}
			host := r.Host
			if h, _, err := net.SplitHostPort(host); err == nil {
				host = h
			}
			host = strings.Trim(host, "[]")
			if host != "" && host != wifiOpenAPIP && host != "localhost" &&
				!strings.HasPrefix(host, "127.") &&
				!strings.HasPrefix(r.URL.Path, "/api/") &&
				r.URL.Path != "/" &&
				!strings.HasPrefix(r.URL.Path, "/static") &&
				!strings.HasPrefix(r.URL.Path, "/js") &&
				!strings.HasPrefix(r.URL.Path, "/css") &&
				!strings.HasPrefix(r.URL.Path, "/assets") {
				http.Redirect(w, r, captivePortalURL(), http.StatusFound)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func tetheringOn() bool {
	if _, err := os.Stat(wifiSetupAPFlag); err == nil {
		return true
	}
	for _, ip := range lanIPs() {
		if ip == wifiOpenAPIP {
			return true
		}
	}
	return false
}

func disableTethering() error {
	_ = exec.Command(wifiSetupAPBin, "off").Run()
	_ = exec.Command("/anki/bin/vic-setup-ap", "off").Run()
	stopCaptiveDNS()
	return nil
}

func connmanScan() error {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	err := exec.CommandContext(ctx, "busctl", "--system", "call",
		"net.connman", "/net/connman/technology/wifi",
		"net.connman.Technology", "Scan").Run()
	if err == nil {
		return nil
	}
	ctx2, cancel2 := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel2()
	return exec.CommandContext(ctx2, "connmanctl", "scan", "wifi").Run()
}

func parseConnmanctlLine(line string) (name, svc string) {
	line = strings.TrimSpace(line)
	idx := strings.LastIndex(line, " wifi_")
	if idx < 0 {
		return "", ""
	}
	svc = strings.TrimSpace(line[idx+1:])
	left := strings.TrimSpace(line[:idx])
	if strings.HasPrefix(left, "*") {
		fields := strings.Fields(left)
		if len(fields) >= 2 {
			left = strings.Join(fields[1:], " ")
		} else {
			left = ""
		}
	}
	return left, svc
}

func connmanServiceID(ssid string) string {
	if ssid == "" {
		return ""
	}
	out, err := exec.Command("connmanctl", "services").CombinedOutput()
	if err != nil {
		return ""
	}
	hexSSID := strings.ToLower(hex.EncodeToString([]byte(ssid)))
	var hexHit string
	for _, line := range strings.Split(string(out), "\n") {
		name, svc := parseConnmanctlLine(line)
		if svc == "" {
			continue
		}
		if name == ssid {
			return svc
		}
		if hexHit == "" && hexSSID != "" && strings.Contains(strings.ToLower(svc), hexSSID) {
			hexHit = svc
		}
	}
	return hexHit
}

func connmanConnectService(svc string) error {
	if svc == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, "connmanctl", "connect", svc).Run(); err == nil {
		return nil
	}
	ctx2, cancel2 := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel2()
	return exec.CommandContext(ctx2, "busctl", "--system", "call",
		"net.connman", "/net/connman/service/"+svc,
		"net.connman.Service", "Connect").Run()
}

func connmanConnectNamed(ssid string) error {
	return connmanConnectService(connmanServiceID(ssid))
}

func connmanConnectPreferred(ssid, svc string) error {
	if svc != "" {
		if err := connmanConnectService(svc); err == nil {
			return nil
		}
	}
	if ssid == "" {
		return nil
	}
	if connmanServiceID(ssid) == "" {
		_ = connmanScan()
		time.Sleep(1500 * time.Millisecond)
	}
	return connmanConnectNamed(ssid)
}

func connmanDisconnectNamed(ssid string) error {
	svc := connmanServiceID(ssid)
	if svc == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "connmanctl", "disconnect", svc).Run()
}

func connmanSetAutoConnect(ssid string, on bool) error {
	svc := connmanServiceID(ssid)
	if svc == "" {
		return nil
	}
	val := "no"
	if on {
		val = "yes"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "connmanctl", "config", svc, "--autoconnect", val).Run()
}

func connmanServiceState(ssid string) string {
	svc := connmanServiceID(ssid)
	if svc == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "busctl", "--system", "get-property",
		"net.connman", "/net/connman/service/"+svc, "net.connman.Service", "State").Output()
	if err != nil {
		return ""
	}
	s := strings.TrimSpace(string(out))
	s = strings.TrimPrefix(s, "s ")
	return strings.Trim(s, `"`)
}

func connmanServiceBlock(id string, creds wifiCreds, autoConnect bool) []byte {
	hexSSID := hex.EncodeToString([]byte(creds.SSID))
	sec := "psk"
	passLine := "Passphrase = " + creds.Pass + "\n"
	if creds.Pass == "" {
		sec = "none"
		passLine = ""
	}
	hiddenLine := ""
	if creds.Hidden {
		hiddenLine = "Hidden = true\n"
	}
	ac := "false"
	if autoConnect {
		ac = "true"
	}
	body := "[service_" + id + "]\n" +
		"Type = wifi\n" +
		"Name = " + creds.SSID + "\n" +
		"SSID = " + hexSSID + "\n" +
		"Security = " + sec + "\n" +
		passLine +
		hiddenLine +
		"IPv4 = dhcp\n" +
		"AutoConnect = " + ac + "\n"
	return []byte(body)
}

// saveWifiForNextBoot stores SSID + password for ConnMan AutoConnect on the
// next power-on. It does not join now and does not drop the setup hotspot.
func saveWifiForNextBoot(ssid, pass string, hidden bool) error {
	ssid = strings.TrimSpace(ssid)
	if err := validateWifiCreds(ssid, pass); err != nil {
		return err
	}
	if err := writeConnmanProvision(ssid, pass, hidden); err != nil {
		return fmt.Errorf("không lưu được WiFi: %v", err)
	}
	preferOnlySSID(ssid)
	setAutoConnectNamed(ssid, true)
	updateSavedPassphrase(ssid, pass)
	wifiLog("saved wifi for next boot ssid=%q (no connect, hotspot kept)", ssid)
	return nil
}

func updateSavedPassphrase(ssid, pass string) {
	ents, err := os.ReadDir(wifiConnmanStateDir)
	if err != nil {
		return
	}
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		p := filepath.Join(wifiConnmanStateDir, e.Name(), "settings")
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		txt := string(b)
		if !strings.Contains(txt, "Name = "+ssid) && !strings.Contains(txt, "Name="+ssid) {
			continue
		}
		lines := strings.Split(strings.ReplaceAll(txt, "\r\n", "\n"), "\n")
		found := false
		for i, line := range lines {
			trim := strings.TrimSpace(line)
			if strings.HasPrefix(trim, "Passphrase=") || strings.HasPrefix(trim, "Passphrase =") {
				if strings.Contains(trim, " = ") || strings.HasPrefix(trim, "Passphrase =") {
					lines[i] = "Passphrase = " + pass
				} else {
					lines[i] = "Passphrase=" + pass
				}
				found = true
			}
		}
		if !found && pass != "" {
			lines = append(lines, "Passphrase="+pass)
		}
		_ = os.WriteFile(p, []byte(strings.Join(lines, "\n")), 0600)
	}
}

func writeConnmanProvision(ssid, pass string, hidden bool) error {
	if err := os.MkdirAll(wifiConnmanStateDir, 0755); err != nil {
		return err
	}
	return os.WriteFile(wifiConnmanConfig, connmanServiceBlock("wireos", wifiCreds{
		SSID: ssid, Pass: pass, Hidden: hidden,
	}, true), 0600)
}

// Keep the current home SSID provisioned while trying a new one from :8080.
func writeConnmanTryWithPrev(prev []byte, creds wifiCreds) error {
	if err := os.MkdirAll(wifiConnmanStateDir, 0755); err != nil {
		return err
	}
	prevTxt := strings.TrimSpace(string(prev))
	same := strings.Contains(prevTxt, "Name = "+creds.SSID+"\n") ||
		strings.Contains(prevTxt, "Name = "+creds.SSID+"\r") ||
		strings.Contains(prevTxt, "Name="+creds.SSID)
	if prevTxt == "" || same {
		return writeConnmanProvision(creds.SSID, creds.Pass, creds.Hidden)
	}
	body := prevTxt + "\n\n" + string(connmanServiceBlock("wireos_try", creds, true))
	return os.WriteFile(wifiConnmanConfig, []byte(body), 0600)
}

// Turn off AutoConnect on other saved networks so "change WiFi" actually switches.
func preferOnlySSID(ssid string) {
	ents, err := os.ReadDir(wifiConnmanStateDir)
	if err != nil {
		return
	}
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		p := filepath.Join(wifiConnmanStateDir, e.Name(), "settings")
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		txt := string(b)
		if !strings.Contains(txt, "Type = wifi") && !strings.Contains(txt, "Type=wifi") {
			continue
		}
		if strings.Contains(txt, "Name = "+ssid) || strings.Contains(txt, "Name="+ssid) {
			continue
		}
		out := strings.ReplaceAll(txt, "AutoConnect = true", "AutoConnect = false")
		out = strings.ReplaceAll(out, "AutoConnect=true", "AutoConnect=false")
		if !strings.Contains(strings.ToLower(out), "autoconnect") {
			out += "\nAutoConnect = false\n"
		}
		_ = os.WriteFile(p, []byte(out), 0600)
	}
}

func setupAPCreds() (ssid, pass string) {
	ssid = robotName()
	pass = ""
	b, err := os.ReadFile(wifiSetupAPFlag)
	if err != nil {
		return ssid, pass
	}
	lines := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	if len(lines) >= 1 && strings.TrimSpace(lines[0]) != "" {
		ssid = strings.TrimSpace(lines[0])
	}
	return ssid, pass
}

func robotName() string {
	out, err := exec.Command("/bin/getprop", "anki.robot.name").Output()
	name := strings.TrimSpace(string(out))
	if err != nil || name == "" {
		return "Vector"
	}
	return name
}

func setupAPIP() string {
	for _, ip := range lanIPs() {
		if ip == wifiOpenAPIP {
			return ip
		}
	}
	return wifiOpenAPIP
}

func clientSSID() string {
	// Prefer iw — iwgetid is not installed on VicOS.
	if out, err := exec.Command("iw", "dev", "wlan0", "link").Output(); err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "SSID:") {
				return strings.TrimSpace(strings.TrimPrefix(line, "SSID:"))
			}
		}
	}
	if out, err := exec.Command("iwgetid", "-r").Output(); err == nil {
		if s := strings.TrimSpace(string(out)); s != "" {
			return s
		}
	}
	out, err := exec.Command("connmanctl", "services").CombinedOutput()
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(out), "\n") {
		if !strings.Contains(line, "*A") {
			continue
		}
		name, _ := parseConnmanctlLine(line)
		if name != "" {
			return name
		}
	}
	return ""
}

func lanIPs() []string {
	var ips []string
	ifaces, err := net.Interfaces()
	if err != nil {
		return ips
	}
	for _, iface := range ifaces {
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			ip, _, err := net.ParseCIDR(a.String())
			if err != nil || ip == nil || ip.IsLoopback() || ip.To4() == nil {
				continue
			}
			ips = append(ips, ip.String())
		}
	}
	return ips
}

type wifiNet struct {
	SSID   string `json:"ssid"`
	Signal int    `json:"signal"`
	Secure bool   `json:"secure"`
}

func (m *WifiSetup) scanNetworks() ([]wifiNet, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	ap := tetheringOn()
	var nets []wifiNet
	// D-Bus Name + hex path keep spaces ("Huynh 2.4"). iwlist cannot scan
	// during hotspot; ConnMan services / last good cache still can.
	nets = mergeWifiNets(nets, listConnmanWifiNets())

	if !ap {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		var scanned []wifiNet
		if out, err := exec.CommandContext(ctx, "iwlist", "wlan0", "scan").CombinedOutput(); err == nil {
			scanned = parseIwlist(string(out))
		}
		// Decide the fallback from this scan's result, not from pre-existing
		// ConnMan services. Otherwise one stale service prevents `iw` from
		// discovering the rest of the nearby networks.
		if len(scanned) == 0 {
			if out, err := exec.CommandContext(ctx, "iw", "dev", "wlan0", "scan").CombinedOutput(); err == nil {
				scanned = parseIwScan(string(out))
			}
		}
		nets = mergeWifiNets(nets, scanned)
		cancel()
		_ = connmanScan()
	}

	if out, err := exec.Command("connmanctl", "services").CombinedOutput(); err == nil {
		nets = mergeWifiNets(nets, parseConnmanctl(string(out)))
	}
	nets = mergeWifiNets(nets, loadWifiScanCache())
	sort.Slice(nets, func(i, j int) bool { return nets[i].Signal > nets[j].Signal })
	if len(nets) > 40 {
		nets = nets[:40]
	}
	if len(nets) > 0 {
		saveWifiScanCache(nets)
	}
	return nets, nil
}

func saveWifiScanCache(nets []wifiNet) {
	if len(nets) == 0 {
		return
	}
	b, err := json.Marshal(nets)
	if err != nil {
		return
	}
	_ = os.MkdirAll("/data/wired", 0755)
	if err := os.WriteFile(wifiScanCache, b, 0644); err != nil {
		wifiLog("scan cache write %s: %v", wifiScanCache, err)
	}
	_ = os.WriteFile(wifiScanCacheRun, b, 0644)
	_ = os.Remove(wifiScanCacheLegacy)
}

func loadWifiScanCache() []wifiNet {
	for _, p := range []string{wifiScanCache, wifiScanCacheRun, wifiScanCacheLegacy} {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var nets []wifiNet
		if json.Unmarshal(b, &nets) != nil {
			continue
		}
		if len(nets) > 0 {
			return nets
		}
	}
	return nil
}

func mergeWifiNets(dst, src []wifiNet) []wifiNet {
	by := map[string]wifiNet{}
	for _, n := range dst {
		if n.SSID == "" {
			continue
		}
		by[n.SSID] = n
	}
	for _, n := range src {
		if n.SSID == "" {
			continue
		}
		old, ok := by[n.SSID]
		if !ok || n.Signal > old.Signal {
			by[n.SSID] = n
		} else if n.Secure {
			old.Secure = true
			by[n.SSID] = old
		}
	}
	for short := range by {
		for full, fn := range by {
			if !wifiSSIDTruncatedOf(full, short) {
				continue
			}
			if fn.Signal < by[short].Signal {
				fn.Signal = by[short].Signal
			}
			if by[short].Secure {
				fn.Secure = true
			}
			by[full] = fn
			delete(by, short)
			break
		}
	}
	out := make([]wifiNet, 0, len(by))
	for _, n := range by {
		out = append(out, n)
	}
	return out
}

func wifiSSIDTruncatedOf(full, short string) bool {
	if short == "" || full == short || len(full) <= len(short) {
		return false
	}
	if strings.HasSuffix(full, " "+short) {
		return true
	}
	trim := strings.TrimPrefix(short, "_")
	return trim != "" && strings.HasSuffix(full, "_"+trim)
}

func unescapeIwSSID(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if i+3 < len(s) && s[i] == '\\' && (s[i+1] == 'x' || s[i+1] == 'X') {
			v, err := strconv.ParseUint(s[i+2:i+4], 16, 8)
			if err == nil {
				b.WriteByte(byte(v))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func parseIwlist(out string) []wifiNet {
	var nets []wifiNet
	var cur wifiNet
	freqOK := true
	started := false
	flush := func() {
		if started && cur.SSID != "" && freqOK {
			nets = append(nets, cur)
		}
	}
	for _, line := range strings.Split(out, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "Cell ") {
			flush()
			cur = wifiNet{}
			freqOK = true
			started = true
			continue
		}
		if strings.HasPrefix(t, "Frequency:") && strings.Contains(t, "5.") {
			freqOK = false
		}
		if strings.HasPrefix(t, "ESSID:") {
			s := strings.TrimPrefix(t, "ESSID:")
			s = strings.Trim(s, `"`)
			if s != "" && s != "<hidden>" {
				cur.SSID = unescapeIwSSID(s)
			}
		}
		if strings.HasPrefix(t, "Encryption key:") {
			cur.Secure = strings.Contains(t, "on")
		}
		if i := strings.Index(t, "Signal level="); i >= 0 {
			rest := t[i+len("Signal level="):]
			if j := strings.IndexAny(rest, " /"); j > 0 {
				if v, err := strconv.Atoi(rest[:j]); err == nil {
					if strings.Contains(rest, "dBm") || v < 0 {
						cur.Signal = dbmToPct(v)
					} else {
						cur.Signal = v
					}
				}
			} else if v, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(rest), "dBm")); err == nil {
				cur.Signal = dbmToPct(v)
			}
		}
		if i := strings.Index(t, "Quality="); i >= 0 && cur.Signal == 0 {
			rest := t[i+len("Quality="):]
			var a, b int
			if _, err := fmt.Sscanf(rest, "%d/%d", &a, &b); err == nil && b > 0 {
				cur.Signal = a * 100 / b
			}
		}
	}
	flush()
	return nets
}

func parseIwScan(out string) []wifiNet {
	var nets []wifiNet
	var cur wifiNet
	freqOK := true
	started := false
	flush := func() {
		if started && cur.SSID != "" && freqOK {
			nets = append(nets, cur)
		}
	}
	for _, line := range strings.Split(out, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "BSS ") {
			flush()
			cur = wifiNet{}
			freqOK = true
			started = true
			continue
		}
		if strings.HasPrefix(t, "freq:") {
			var f int
			fmt.Sscanf(strings.TrimPrefix(t, "freq:"), "%d", &f)
			if f >= 5000 {
				freqOK = false
			}
		}
		if strings.HasPrefix(t, "signal:") {
			var dbm float64
			fmt.Sscanf(strings.TrimPrefix(t, "signal:"), "%f", &dbm)
			cur.Signal = dbmToPct(int(dbm))
		}
		if strings.HasPrefix(t, "SSID:") {
			s := strings.TrimSpace(strings.TrimPrefix(t, "SSID:"))
			if s != "" {
				cur.SSID = unescapeIwSSID(s)
			}
		}
		if strings.HasPrefix(t, "RSN:") || strings.HasPrefix(t, "WPA:") || strings.Contains(t, "Privacy") {
			cur.Secure = true
		}
	}
	flush()
	return nets
}

func stripConnmanServiceFlags(name string) string {
	s := strings.TrimSpace(name)
	s = strings.TrimPrefix(s, "*")
	s = strings.TrimSpace(s)
	i := 0
	for i < len(s) && (s[i] == 'A' || s[i] == 'O' || s[i] == 'R') {
		i++
	}
	if i > 0 && i < len(s) && s[i] == ' ' {
		s = strings.TrimSpace(s[i:])
	}
	return s
}

// ssidFromConnmanPath decodes the hex SSID the same way Anki
// GetHexSsidFromServicePath does: skip wifi_<12-char-mac>_, read until next _.
// Do not strings.Split the whole path — that is fine for hex, but the display
// name "Huynh 2.4" must never be used as the source of truth.
func ssidFromConnmanPath(path string) string {
	path = strings.TrimSpace(path)
	i := strings.Index(path, "wifi_")
	if i < 0 {
		return ""
	}
	path = path[i:]
	const prefix = len("wifi_") + 12 + 1
	if len(path) <= prefix {
		return ""
	}
	hexSSID := path[prefix:]
	if j := strings.IndexByte(hexSSID, '_'); j >= 0 {
		hexSSID = hexSSID[:j]
	}
	raw, err := hex.DecodeString(hexSSID)
	if err != nil || len(raw) == 0 {
		return ""
	}
	s := string(raw)
	if !utf8.ValidString(s) {
		return ""
	}
	for _, r := range s {
		if r < 32 || r == 127 {
			return ""
		}
	}
	return s
}

func parseConnmanctl(out string) []wifiNet {
	var nets []wifiNet
	for _, line := range strings.Split(out, "\n") {
		name, path := parseConnmanctlLine(line)
		if path == "" {
			continue
		}
		// Hex path is authoritative — connmanctl columns keep only the last word
		// of "Huynh 2.4" / "MINH THIEN" / "Xuan An".
		if decoded := ssidFromConnmanPath(path); decoded != "" {
			name = decoded
		} else {
			name = stripConnmanServiceFlags(name)
		}
		if name == "" {
			continue
		}
		secure := strings.Contains(path, "_psk") ||
			strings.Contains(path, "_ieee8021x") ||
			strings.Contains(path, "_wep")
		nets = append(nets, wifiNet{SSID: name, Signal: 50, Secure: secure})
	}
	return nets
}

func dbmToPct(dbm int) int {
	// Typical: -30 dBm ≈ 100, -90 dBm ≈ 0
	if dbm > 0 {
		return dbm
	}
	n := (dbm + 90) * 100 / 60
	if n < 0 {
		return 0
	}
	if n > 100 {
		return 100
	}
	return n
}

const wifiPortalCSS = `
:root{color-scheme:dark;font-family:Arial,sans-serif}
*{box-sizing:border-box}
body{margin:0;padding:18px 12px 32px;background:#050505;color:#fff}
.container{width:100%;max-width:620px;margin:0 auto;padding:18px;border:1px solid #3a3a3a;border-radius:14px;background:#1f1f1f}
h1{margin:0 0 8px;color:#67e8f9;font-size:24px;text-align:center}
.subtitle{margin:0 0 16px;color:#b3b3b3;text-align:center;font-size:14px}
.hotspot-head{display:flex;align-items:center;justify-content:space-between;margin:0 0 14px}.hotspot-logo{width:44px;height:44px;border-radius:10px}.hotspot-menu{position:relative}.hotspot-menu summary{display:flex;align-items:center;justify-content:center;width:46px;height:44px;border:1px solid #444;border-radius:10px;background:#272727;font-size:24px;cursor:pointer;list-style:none}.hotspot-menu summary::-webkit-details-marker{display:none}.hotspot-menu nav{position:absolute;z-index:20;top:50px;right:0;display:grid;width:min(280px,82vw);padding:8px;border:1px solid #444;border-radius:12px;background:#171717;box-shadow:0 14px 30px rgba(0,0,0,.45)}.hotspot-menu a{padding:12px 14px;border-radius:8px;color:#fff;text-decoration:none;font-size:15px}.hotspot-menu a:hover,.hotspot-menu a:focus{background:rgba(34,211,238,.14);color:#67e8f9}
.portal-tabs{display:grid;grid-template-columns:1fr 1fr;gap:8px;margin:0 0 16px}.portal-tabs button.active{color:#67e8f9;border-color:rgba(34,211,238,.65);background:rgba(34,211,238,.14)}
.portal-panel[hidden]{display:none}
.help-box{margin:0 0 16px;padding:12px 14px;border:1px solid #444;border-radius:10px;background:#2a2a2a;font-size:14px;line-height:1.5}
.help-box p{margin:4px 0}.help-warn{color:#f5c77c}
.wifi-card{padding:16px;border:1px solid #3a3a3a;border-radius:12px;background:#151515}
.wifi-status{margin:0 0 12px;color:#d4d4d4;font-size:14px;line-height:1.45}
.wifi-hint{margin:0 0 10px;color:#b3b3b3;font-size:14px;line-height:1.45}
button{min-height:44px;padding:10px 16px;border:1px solid #3a3a3a;border-radius:10px;background:#272727;color:#fff;font-size:15px;cursor:pointer}
button:hover:not(:disabled),button:focus-visible{border-color:rgba(34,211,238,.65);background:rgba(34,211,238,.16);outline:none}
button:disabled{opacity:.55;cursor:wait}
.wifi-btn-primary{color:#67e8f9;border-color:rgba(34,211,238,.45);background:rgba(34,211,238,.1)}
.wifi-actions{display:flex;margin:0 0 12px}.wifi-actions button{width:100%}
.wifi-choice{margin:14px 0 0;padding:12px;border:1px solid #3a3a3a;border-radius:10px;background:#181818}
.wifi-choice strong{display:block;margin:0 0 6px;color:#67e8f9;font-size:15px}
.wifi-choice p{margin:0 0 10px;color:#c8c8c8;font-size:13px;line-height:1.45}
.wifi-choice button{width:100%}
.wifi-choice.save{border-color:rgba(250,204,21,.35)}
.wifi-choice.save strong{color:#fde68a}
.wifi-choice.save button{color:#fde68a;border-color:rgba(250,204,21,.4);background:rgba(250,204,21,.08)}
.wifi-net-list{display:flex;flex-direction:column;gap:8px;max-height:min(42vh,340px);margin:0 0 16px;overflow-y:auto;-webkit-overflow-scrolling:touch}
.wifi-net{display:flex;align-items:center;justify-content:space-between;gap:12px;width:100%;min-height:50px;padding:10px 12px;text-align:left;background:#202020}
.wifi-net.selected{border-color:rgba(34,211,238,.65);background:rgba(34,211,238,.12);color:#67e8f9}
.wifi-net-name{flex:1 1 auto;min-width:0;font-weight:600;white-space:normal;overflow-wrap:anywhere}
.wifi-net-meta{display:flex;align-items:center;gap:7px;flex:0 0 auto;color:#9ca3af;font-size:12px;white-space:nowrap}
.wifi-bars{display:inline-flex;align-items:flex-end;gap:2px;height:14px}
.wifi-bars i{display:block;width:3px;border-radius:1px;background:#444}.wifi-bars i:nth-child(1){height:4px}.wifi-bars i:nth-child(2){height:7px}.wifi-bars i:nth-child(3){height:10px}.wifi-bars i:nth-child(4){height:14px}.wifi-bars i.on{background:#67e8f9}
.wifi-fields{display:grid;gap:8px}.wifi-fields label{margin-top:4px;color:#ddd;font-size:14px}
.wifi-fields input{width:100%;min-height:46px;padding:10px 12px;border:1px solid #3a3a3a;border-radius:8px;background:#0d0d0d;color:#fff;font-size:16px}
.wifi-fields input:focus{border-color:rgba(34,211,238,.65);outline:none}
.wifi-pass-wrap{position:relative;display:block;width:100%}.wifi-pass-wrap input{padding-right:48px}
.wifi-pass-eye{position:absolute;top:50%;right:5px;transform:translateY(-50%);display:inline-flex;align-items:center;justify-content:center;width:38px;min-height:38px;padding:0;border:0;background:transparent;color:#9ca3af}
.wifi-pass-eye svg{display:none}.wifi-pass-eye .wifi-eye-on{display:block}.wifi-pass-eye[aria-pressed="true"] .wifi-eye-on{display:none}.wifi-pass-eye[aria-pressed="true"] .wifi-eye-off{display:block}
.wifi-banner{margin:12px 0;padding:10px 12px;border-radius:8px;background:rgba(34,211,238,.1);color:#a5f3fc}
.wifi-save-popup{position:fixed;inset:0;z-index:40;display:flex;align-items:center;justify-content:center;padding:18px;background:rgba(0,0,0,.62)}
.wifi-save-popup[hidden]{display:none}
.wifi-save-card{width:min(360px,100%);padding:18px 16px;border:1px solid #3a3a3a;border-radius:12px;background:#1a1a1a;color:#fff;text-align:center}
.wifi-save-card p{margin:0 0 14px;line-height:1.45}
.wifi-save-card.fail p{color:#f5c77c}
.wifi-save-card button{min-height:42px;padding:8px 18px;border:0;border-radius:8px;background:#0891b2;color:#fff;font-size:16px}
.mode-list{display:grid;gap:10px}.mode-option{display:block;width:100%;padding:14px;text-align:left}.mode-option strong{display:block;margin-bottom:5px;font-size:16px}.mode-option span{display:block;color:#aaa;font-size:13px;line-height:1.4}.mode-option.active{color:#67e8f9;border-color:rgba(34,211,238,.65);background:rgba(34,211,238,.12)}.mode-option.active span{color:#c4f6fc}
.mode-status{margin:12px 0 0;padding:10px 12px;border-radius:8px;background:#202020;color:#b3b3b3;font-size:14px;line-height:1.45}
.mode-guide{margin-top:12px;padding:12px 14px;border:1px solid #3a3a3a;border-radius:10px;background:#202020;font-size:14px;line-height:1.5}.mode-guide h2{margin:0 0 8px;color:#67e8f9;font-size:17px}.mode-guide ol{margin:6px 0 10px;padding-left:22px}.mode-guide li{margin:5px 0}.mode-guide p{margin:6px 0}.mode-guide a{color:#67e8f9;overflow-wrap:anywhere}
.technical{margin-top:14px;color:#aaa;font-size:13px}.technical summary{cursor:pointer}.technical p{line-height:1.45}
code{color:#a5f3fc;overflow-wrap:anywhere}
@media(max-width:480px){body{padding:10px 8px 24px}.container{padding:14px}.wifi-card{padding:12px}h1{font-size:21px}}
`

func wifiWaitHTML() string {
	ap, _ := setupAPCreds()
	if ap == "" {
		ap = "Vector XXXX"
	}
	return `<!doctype html><html lang="vi"><head>
<meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta http-equiv="refresh" content="2;url=/#wifi">
<title>Vector · Đã gửi WiFi</title>
<style>` + wifiPortalCSS + `</style>
</head><body>
<div id="wifiToast" class="wifi-toast wifi-toast-ok" role="status">
<span class="wifi-toast-mark">✓</span>
<span>Đã gửi thành công!</span>
</div>
<div class="container">
<h2>Đã gửi thành công</h2>
<p>Robot đã nhận WiFi nhà. Đợi khoảng <b>30 giây</b>: hotspot tắt để thử vào mạng nhà.</p>
<p>• Thành công: mở <code>http://&lt;IP-robot&gt;:8080/</code></p>
<p>• Thất bại: hotspot <b>` + html.EscapeString(ap) + `</b> bật lại — nối phone vào đó rồi nhập lại mật khẩu.</p>
</div></body></html>`
}

func wifiPageHTML(st map[string]interface{}, errMsg string, _ bool) string {
	ap, _ := st["ap"].(bool)
	apSSID, _ := st["ap_ssid"].(string)
	apIP, _ := st["ap_ip"].(string)
	cur, _ := st["client_ssid"].(string)
	mode := "Đã có mạng LAN"
	if ap {
		mode = "Hotspot cấu hình — nối WiFi nhà bên dưới"
	}
	banner := ""
	popup := ""
	if errMsg == "saved" {
		popup = `<div id="wifiSavePopup" class="wifi-save-popup" role="dialog" aria-modal="true"><div class="wifi-save-card"><p>Đã lưu WiFi thành công. Tắt robot rồi mở lại.</p><button type="button" onclick="document.getElementById('wifiSavePopup').hidden=true">Đóng</button></div></div>`
	} else if strings.HasPrefix(errMsg, "savefail:") {
		reason := strings.TrimPrefix(errMsg, "savefail:")
		popup = `<div id="wifiSavePopup" class="wifi-save-popup" role="dialog" aria-modal="true"><div class="wifi-save-card fail"><p>Lưu WiFi thất bại. ` + html.EscapeString(reason) + `</p><button type="button" onclick="document.getElementById('wifiSavePopup').hidden=true">Đóng</button></div></div>`
		banner = `<p class="help-warn">Lưu WiFi thất bại. ` + html.EscapeString(reason) + `</p>`
	} else if errMsg != "" {
		banner = `<p class="help-warn">` + html.EscapeString(errMsg) + `</p>`
	} else if last, _ := st["last_error"].(string); last != "" {
		banner = `<p class="help-warn">` + html.EscapeString(last) + `</p>`
	}
	curEsc := html.EscapeString(cur)
	if curEsc == "" {
		curEsc = "(chưa nối)"
	}
	return `<!doctype html><html lang="vi"><head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Vector · WiFi</title>
<style>` + wifiPortalCSS + `</style>
</head><body>
<main class="container">
<header class="hotspot-head">
<img class="hotspot-logo" src="/portal-assets/vector-logo.png" alt="Vector">
<details class="hotspot-menu">
<summary aria-label="Mở menu">☰</summary>
<nav>
<a href="/wifi">📶 Bắt WiFi</a>
<a href="/portal/#botsettings">⚙️ Cài đặt bot</a>
<a href="/portal/#xiaozhi">💜 Xiaozhi</a>
<a href="/portal/#control">🎮 Điều khiển</a>
</nav>
</details>
</header>
<h1>📶 Vector · WiFi nhà</h1>
<p class="subtitle">` + html.EscapeString(mode) + ` · chỉ WiFi <b>2.4 GHz</b></p>
<nav class="portal-tabs">
<button type="button" id="tabWifi" class="active" onclick="showPortalTab('wifi')">Bắt WiFi</button>
<button type="button" id="tabMode" onclick="showPortalTab('mode')">Chế độ kết nối</button>
</nav>
<section id="wifiPanel" class="portal-panel">
` + banner + `
<div class="help-box">
<p><b>Hotspot robot:</b> <code>` + html.EscapeString(apSSID) + `</code> · mạng mở, không mật khẩu</p>
<p><b>Trang cấu hình:</b> <code>http://` + html.EscapeString(apIP) + `/wifi</code></p>
<p><b>WiFi hiện tại:</b> <code>` + curEsc + `</code></p>
</div>
<section class="wifi-card">
<p class="wifi-status">Chọn mạng WiFi nhà rồi nhập mật khẩu.</p>
<p id="wifiScanHint" class="wifi-hint">Danh sách được quét đầy đủ trước khi robot mở hotspot.</p>
<div class="wifi-actions"><button type="button" id="wifiScanBtn" class="wifi-btn-primary" onclick="wifiScanPortal()">Quét lại danh sách</button></div>
<div id="wifiNetworkList" class="wifi-net-list"></div>
<form method="post" action="/wifi" onsubmit="return checkWifi()">
<div class="wifi-fields">
<label for="ssid">Tên WiFi nhà (SSID) — hoặc gõ tay nếu mạng ẩn</label>
<input name="ssid" id="ssid" required autocomplete="off" autocapitalize="off" spellcheck="false" placeholder="Chọn trong danh sách hoặc gõ tay">
<label for="pass">Mật khẩu WiFi nhà</label>
<span class="wifi-pass-wrap">
<input name="pass" id="pass" type="password" minlength="8" autocomplete="current-password" placeholder="Mật khẩu WiFi nhà">
<button type="button" id="passEye" class="wifi-pass-eye" aria-label="Hiện mật khẩu" aria-pressed="false" onclick="(function(b){var i=document.getElementById('pass');if(!i||!b)return;var s=i.type==='password';i.type=s?'text':'password';b.setAttribute('aria-pressed',s?'true':'false');b.setAttribute('aria-label',s?'Ẩn mật khẩu':'Hiện mật khẩu');})(this)">
<svg class="wifi-eye-on" viewBox="0 0 24 24" width="20" height="20" aria-hidden="true"><path fill="currentColor" d="M12 5c-5 0-9.27 3.11-11 7 1.73 3.89 6 7 11 7s9.27-3.11 11-7c-1.73-3.89-6-7-11-7zm0 12a5 5 0 1 1 0-10 5 5 0 0 1 0 10zm0-2.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5z"/></svg>
<svg class="wifi-eye-off" viewBox="0 0 24 24" width="20" height="20" aria-hidden="true"><path fill="currentColor" d="M2.1 3.51 3.51 2.1l18.39 18.39-1.41 1.41-3.13-3.13A12.3 12.3 0 0 1 12 19c-5 0-9.27-3.11-11-7a13.5 13.5 0 0 1 4.2-5.05L2.1 3.51zM12 7a5 5 0 0 1 4.9 4.02l-1.57-1.57A2.5 2.5 0 0 0 12.55 8.1L12 7zm0-2c5 0 9.27 3.11 11 7a13.6 13.6 0 0 1-3.35 4.36l-1.45-1.45A11.5 11.5 0 0 0 21.05 12C19.5 8.8 16 7 12 7c-.7 0-1.38.08-2.03.23L8.4 5.66C9.52 5.23 10.73 5 12 5z"/></svg>
</button>
</span>
</div>
<p id="wifiFormMsg" class="wifi-banner wifi-banner-ok" style="display:none"></p>
<div class="wifi-choice">
<strong>1. Kết nối ngay</strong>
<p>Robot tắt hotspot và kết nối ngay vào mạng đã chọn. Nếu thất bại, hotspot sẽ bật lại để nhập lại.</p>
<button type="submit" class="wifi-btn-primary" onclick="wifiPickAction('')" ontouchstart="wifiPickAction('')">Áp dụng mạng</button>
</div>
<div class="wifi-choice save">
<strong>2. Chỉ lưu, kết nối sau</strong>
<p>Chỉ lưu tên và mật khẩu, hotspot vẫn bật. Tắt robot rồi mở lại thì robot mới tự bắt mạng đã lưu. Dùng khi bắt bằng hotspot bị lỗi.</p>
<button type="submit" name="action" value="save" class="wifi-btn-primary" onclick="wifiPickAction('save')" ontouchstart="wifiPickAction('save')">Lưu WiFi</button>
</div>
</form>
<details class="technical"><summary>Chi tiết kỹ thuật</summary><p>Robot dùng một radio WiFi. Danh sách được lưu ngay trước khi chuyển radio sang hotspot; sau khi áp dụng, hotspot sẽ tắt để nối mạng đã chọn.</p></details>
</section>
</section>
<section id="modePanel" class="portal-panel" hidden>
<div class="help-box">
<p><b>Chọn cách cấu hình WiFi khi robot bị mất mạng.</b></p>
<p>Lựa chọn này được lưu qua cả Clear User Data.</p>
</div>
<div class="wifi-card">
<div class="mode-list">
<button type="button" id="modeHotspot" class="mode-option" onclick="setPortalMode('hotspot')">
<strong>📡 Hotspot mở</strong>
<span>Robot phát WiFi riêng và tự mở trang 192.168.4.1 để nhập mạng nhà.</span>
</button>
<button type="button" id="modeBle" class="mode-option" onclick="setPortalMode('ble')">
<strong>Bluetooth (BLE)</strong>
<span>Tắt hotspot và quay về luồng ghép nối Bluetooth gốc của Vector.</span>
</button>
</div>
<p id="modeStatus" class="mode-status">Đang đọc chế độ hiện tại…</p>
<section id="modeGuideHotspot" class="mode-guide">
<h2>📡 Bắt WiFi bằng Hotspot</h2>
<p>Khi robot mất WiFi, kết nối điện thoại hoặc máy tính vào hotspot mang tên robot. Mở <code>http://192.168.4.1/</code>, chọn WiFi nhà rồi nhập mật khẩu.</p>
</section>
<section id="modeGuideBle" class="mode-guide" hidden>
<h2>Bluetooth (BLE) — hướng dẫn chi tiết</h2>
<ol>
<li>Mở <a href="https://wpsetup.keriganc.com/html/main.html" target="_blank" rel="noopener noreferrer">Vector Web Setup</a> bằng Chrome hoặc Edge.</li>
<li>Đặt robot lên đế sạc.</li>
<li>Nhấn nút lưng 2 lần nhanh; chờ mặt robot hiện mã ghép nối gồm 6 ký tự.</li>
<li>Trên Web Setup, bấm <b>Pair</b>, chọn robot rồi nhập đúng 6 ký tự đang hiện trên mặt.</li>
<li>Chọn WiFi nhà, nhập mật khẩu và chờ robot kết nối hoàn tất.</li>
</ol>
<p class="help-warn">Nếu bị lỗi: tắt robot, mở lại, đặt lên đế sạc rồi nhấn nút lưng 2 lần và thực hiện lại từ đầu.</p>
</section>
</div>
</section>
</main>
` + popup + `
<script>
var wifiOpen=false;
function showPortalTab(name){
  var wifi=name==='wifi';
  document.getElementById('wifiPanel').hidden=!wifi;
  document.getElementById('modePanel').hidden=wifi;
  document.getElementById('tabWifi').classList.toggle('active',wifi);
  document.getElementById('tabMode').classList.toggle('active',!wifi);
  if(!wifi)loadPortalMode();
}
function renderPortalMode(mode){
  document.getElementById('modeHotspot').classList.toggle('active',mode==='hotspot');
  document.getElementById('modeBle').classList.toggle('active',mode==='ble');
  document.getElementById('modeGuideHotspot').hidden=mode!=='hotspot';
  document.getElementById('modeGuideBle').hidden=mode!=='ble';
}
function loadPortalMode(){
  var out=document.getElementById('modeStatus');
  fetch('/api/mods/WifiSetup/mode',{cache:'no-store'}).then(function(r){return r.json()}).then(function(j){
    var mode=j.mode==='ble'?'ble':'hotspot';
    renderPortalMode(mode);
    out.textContent='Đang dùng: '+(mode==='ble'?'Bluetooth (BLE)':'Hotspot')+(j.ap?' · hotspot đang bật':'');
  }).catch(function(){out.textContent='Không đọc được chế độ hiện tại.';});
}
function setPortalMode(mode){
  var out=document.getElementById('modeStatus');
  renderPortalMode(mode);
  out.textContent='Đang chuyển sang '+(mode==='ble'?'Bluetooth…':'Hotspot…');
  fetch('/api/mods/WifiSetup/mode',{
    method:'POST',
    headers:{'Content-Type':'application/x-www-form-urlencoded'},
    body:'mode='+encodeURIComponent(mode)
  }).then(function(r){return r.json()}).then(function(j){
    if(j.status==='error')throw new Error(j.message||'Không lưu được');
    renderPortalMode(j.mode);
    if(mode==='ble'){
      out.textContent='Đã chọn Bluetooth. Hotspot sẽ tắt trong vài giây; hãy mở luồng ghép nối BLE.';
    }else{
      out.textContent='Đã chọn Hotspot. Robot sẽ dùng hotspot vào lần mất WiFi tiếp theo.';
    }
  }).catch(function(e){out.textContent='Lỗi đổi chế độ: '+e.message;loadPortalMode();});
}
function wifiBars(pct){
  var n=pct>=75?4:pct>=50?3:pct>=25?2:1,h='<span class="wifi-bars" aria-hidden="true">';
  for(var i=1;i<=4;i++)h+='<i class="'+(i<=n?'on':'')+'"></i>';
  return h+'</span>';
}
function wifiScanPortal(){
  var list=document.getElementById('wifiNetworkList');
  var hint=document.getElementById('wifiScanHint');
  var btn=document.getElementById('wifiScanBtn');
  if(btn) btn.disabled=true;
  if(hint) hint.textContent='Đang quét mạng 2.4 GHz…';
  fetch('/api/mods/WifiSetup/scan').then(function(r){return r.json()}).then(function(j){
    var nets=j.networks||[];
    list.innerHTML='';
    if(!nets.length){
      hint.textContent=j.ap?'Đang hotspot — quét có thể trống. Gõ tay SSID bên dưới.':'Không thấy mạng. Gõ tay SSID.';
      return;
    }
    hint.textContent='Chọn mạng rồi nhập mật khẩu.';
    nets.forEach(function(n){
      var b=document.createElement('button');
      b.type='button';
      b.className='wifi-net';
      b.dataset.ssid=n.ssid;
      b.innerHTML='<span class="wifi-net-name">'+escapeHtml(n.ssid)+'</span><span class="wifi-net-meta">'+wifiBars(n.signal||0)+(n.secure?' 🔒':' mở')+'</span>';
      b.onclick=function(){
        document.querySelectorAll('.wifi-net').forEach(function(x){x.classList.remove('selected')});
        b.classList.add('selected');
        document.getElementById('ssid').value=n.ssid;
        wifiOpen=!n.secure;
        var p=document.getElementById('pass');
        if(wifiOpen){p.removeAttribute('minlength');p.placeholder='Mạng mở — để trống';}
        else{p.setAttribute('minlength','8');p.placeholder='';p.focus();}
      };
      list.appendChild(b);
    });
  }).catch(function(){
    if(hint) hint.textContent='Không quét được. Gõ tay SSID.';
  }).then(function(){ if(btn) btn.disabled=false; });
}
function escapeHtml(s){return String(s).replace(/[&<>"']/g,function(c){return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c];});}
var wifiFormArmed=false;
var wifiChosenAction='';
function wifiPickAction(v){ wifiChosenAction=v||''; }
function checkWifi(){
  var p=document.getElementById('pass');
  if(!wifiOpen && p.value.length<8){alert('Mật khẩu WiFi nhà phải từ 8 ký tự');return false;}
  if(wifiFormArmed) return true;
  var msg=document.getElementById('wifiFormMsg');
  if(msg){ msg.style.display='block'; msg.className='wifi-banner wifi-banner-wait'; msg.textContent='Đang gửi WiFi cho robot…'; }
  var saving=wifiChosenAction==='save';
  var act=document.getElementById('wifiAction');
  if(!act){
    act=document.createElement('input');
    act.type='hidden';
    act.name='action';
    act.id='wifiAction';
    document.querySelector('form').appendChild(act);
  }
  act.value=saving?'save':'';
  var btn=saving?document.querySelector('form button[value="save"]'):document.querySelector('form button[type="submit"]');
  if(btn){ btn.disabled=true; btn.textContent=saving?'Đang lưu…':'Đang gửi…'; }
  if(msg && saving) msg.textContent='Đang lưu WiFi…';
  wifiFormArmed=true;
  requestAnimationFrame(function(){
    requestAnimationFrame(function(){
      document.querySelector('form').submit();
    });
  });
  return false;
}
wifiScanPortal();
</script>
</body></html>`
}
