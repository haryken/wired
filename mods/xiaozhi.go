package mods

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/os-vector/wired/vars"
)

var xiaozhiConfigPath = "/data/data/com.anki.victor/persistent/xiaozhi/xiaozhi.json"

// XiaozhiCfg mirrors the shared config JSON at xiaozhiConfigPath.
type XiaozhiCfg struct {
	Enabled               bool   `json:"enabled"`
	OTABaseURL            string `json:"ota_base_url"`
	Endpoint              string `json:"endpoint"`
	DeviceID              string `json:"device_id"`
	ClientID              string `json:"client_id"`
	Token                 string `json:"token"`
	ProtocolVersion       int    `json:"protocol_version"`
	AutoApplyOTAWebsocket bool   `json:"auto_apply_ota_websocket"`
	ConversationMode      string `json:"conversation_mode"`
	IdleTimeoutSec        int    `json:"idle_timeout_sec"`
	TTSMode               string `json:"tts_mode"`
	// GameGoogleTTSVI enables Google TTS game comments (always on in UI; kept for compat).
	GameGoogleTTSVI bool `json:"game_google_tts_vi"`
	// GameGoogleTTSLang is Google Translate TTS language (vi, en, zh-CN, …). Default vi.
	GameGoogleTTSLang string `json:"game_google_tts_lang,omitempty"`
	// IdentityMode: "vi_pool" = shared Vietnamese preset; "course" = English
	// teaching course pool; "custom" = xiaozhi.me pair.
	IdentityMode string `json:"identity_mode,omitempty"`
	// English-teaching course (see xiaozhi_course.go). Maps keyed by course
	// index; CourseUnit by "<course>.<book>" (unit 1-based).
	CourseIdx   int            `json:"course_idx,omitempty"`
	CourseVoice map[string]int `json:"course_voice,omitempty"`
	CourseBook  map[string]int `json:"course_book,omitempty"`
	CourseUnit  map[string]int `json:"course_unit,omitempty"`
	StudentName string         `json:"student_name,omitempty"`
	// ListenMode is always "vad" (end of speech). Legacy "fixed" (~6s) is coerced away.
	ListenMode string `json:"listen_mode,omitempty"`
	// MusicSource: "server" (default, Xiaozhi server music) or "youtube"
	// (vic-cloud self.music.play streaming from MusicServerURL).
	MusicSource    string `json:"music_source,omitempty"`
	MusicServerURL string `json:"music_server_url,omitempty"`
	// FaceGreet: vic-cloud greets ("xin chào" detect) when Vector sees a person arrive.
	FaceGreet bool `json:"face_greet,omitempty"`
	// FollowPerson: vic-engine follows a face, or a body if the face is lost. Default off.
	// vic-cloud must keep this key when it rewrites xiaozhi.json.
	FollowPerson bool `json:"follow_person,omitempty"`
	// FaceGreetEveryMin: minimum minutes between face greetings; unset = 5, 0 = no wait.
	FaceGreetEveryMin *int `json:"face_greet_every_min,omitempty"`
	// SelfControlResume: after AI voice self-control finishes, detect "xong hành
	// động" + reopen mic. On = new FW default. UI actions never trigger.
	SelfControlResume bool `json:"self_control_resume,omitempty"`
	// SelfControlImmediate: run the matched action at once and skip the spoken description.
	SelfControlImmediate bool `json:"self_control_immediate,omitempty"`
	// SilencePromptSec: 0 = off (default). 10..50 = after that many quiet seconds
	// while listening, vic-cloud nudges the user ("khơi gợi lại") so the chat
	// does not die when they stay silent too long. One setting for every AI backend.
	SilencePromptSec int `json:"silence_prompt_sec,omitempty"`
	// TTSGainPct scales AI voice in vic-cloud (100 = ALSA full; <100 quieter).
	TTSGainPct int `json:"tts_gain_pct,omitempty"`
	// TTSPlayback: "smooth" (new FW default) or "classic".
	TTSPlayback string `json:"tts_playback,omitempty"`
	// TTSRXMode: "custom" (new FW default) or "fixed84" (legacy always RX 84).
	TTSRXMode string `json:"tts_rx_mode,omitempty"`
	// TTSRXGain: RX 0–124 while AI talks when TTSRXMode=custom (default 84).
	TTSRXGain int `json:"tts_rx_gain,omitempty"`
	// GateRMS is the loudness floor for conversation_mode "gate" (0 = 800).
	GateRMS int `json:"gate_rms,omitempty"`
	// Backend: "" / "xiaozhi" (default) or "openai" (settings in openai.json).
	Backend string `json:"backend,omitempty"`
}

const (
	xiaozhiListenFixed = "fixed"
	xiaozhiListenVAD   = "vad"

	faceGreetEveryMaxMin = 240

	silencePromptMinSec = 10
	silencePromptMaxSec = 50

	ttsGainMinPct = 10 // night-quiet test levels (10/20); rest unchanged
	ttsGainMaxPct = 1000

	ttsPlaybackClassic = "classic"
	ttsPlaybackSmooth  = "smooth"

	ttsRXModeFixed84 = "fixed84"
	ttsRXModeCustom  = "custom"
	ttsRXMin         = 0
	ttsRXMax         = 124
	ttsRXDefault     = 84

	xiaozhiGateRMSMin     = 100
	xiaozhiGateRMSMax     = 4000
	xiaozhiGateRMSDefault = 800

	xiaozhiBackendXiaozhi = "xiaozhi"
	xiaozhiBackendOpenAI  = "openai"
	xiaozhiBackendGemini  = "gemini"
	xiaozhiBackendGrok    = "grok"
	xiaozhiBackendQwen    = "qwen"
	// "Tự chọn AI" (STT → LLM → TTS) is its own choice on the page but runs
	// as backend openai with openai.json mode pipeline; it is never stored.
	xiaozhiBackendPipeline = "pipeline"

	xiaozhiMusicServer     = "server"
	xiaozhiMusicYouTube    = "youtube"
	xiaozhiMusicDefaultURL = "https://youtube.kytuoi.com"
)

// normalizeMusicServerURL mirrors vic-cloud's music.NormalizeServerURL.
func normalizeMusicServerURL(u string) string {
	u = strings.TrimSpace(u)
	if u == "" {
		return xiaozhiMusicDefaultURL
	}
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		u = "https://" + u
	}
	return strings.TrimRight(u, "/")
}

// Read by vic-anim / vic-engine / vic-cloud at stream start (tmpfs, owned anki:anki).
var xiaozhiListenVADFlagPath = "/run/vic-cloud/xiaozhi-listen-vad"

// Anim reads these at wake, before vic-cloud reloads xiaozhi.json.
var (
	xiaozhiAmbientFlagPath     = "/run/vic-cloud/xiaozhi-ambient"
	xiaozhiOpenMicModeFlagPath = "/run/vic-cloud/xiaozhi-openmic-mode"
	xiaozhiOpenMicArmPath      = "/run/vic-cloud/xiaozhi-openmic"
)

// syncXiaozhiConversationFlags applies conversation_mode without a cloud restart.
// Shared by every AI backend (Xiaozhi + Direct API): same /run flags for anim.
// Leaving Kéo dài drops the walking-mic hold. Mở sẵn and Ngưỡng keep the mode
// flag so the next wake opens the mic while Vector is still walking.
func syncXiaozhiConversationFlags(mode string) {
	if mode != "ambient" {
		_ = os.Remove(xiaozhiAmbientFlagPath)
	}
	if mode == "open" || mode == "gate" {
		_ = os.MkdirAll(filepath.Dir(xiaozhiOpenMicModeFlagPath), 0775)
		_ = os.WriteFile(xiaozhiOpenMicModeFlagPath, []byte("1"), 0664)
	} else {
		_ = os.Remove(xiaozhiOpenMicModeFlagPath)
		_ = os.Remove(xiaozhiOpenMicArmPath)
	}
}

func validXiaozhiConvMode(mode string) bool {
	switch mode {
	case "continuous", "stand", "single", "ambient", "open", "gate":
		return true
	default:
		return false
	}
}

func clampXiaozhiGateRMS(n int) int {
	if n < xiaozhiGateRMSMin {
		return xiaozhiGateRMSMin
	}
	if n > xiaozhiGateRMSMax {
		return xiaozhiGateRMSMax
	}
	return n
}

// syncXiaozhiListenVADFlag keeps the VAD flag while AI chat is enabled so the
// next listen uses end-of-speech (fixed ~6s window was removed).
func syncXiaozhiListenVADFlag(cfg XiaozhiCfg) {
	if cfg.Enabled {
		if err := os.MkdirAll(filepath.Dir(xiaozhiListenVADFlagPath), 0775); err == nil {
			_ = os.WriteFile(xiaozhiListenVADFlagPath, []byte("1"), 0664)
		}
		return
	}
	_ = os.Remove(xiaozhiListenVADFlagPath)
}

// isDirectAPIBackend: vic-cloud calls the AI API itself (OpenAI / Gemini
// Live / Grok / Qwen, settings in openai.json) instead of the Xiaozhi server.
func isDirectAPIBackend(b string) bool {
	return b == xiaozhiBackendOpenAI || b == xiaozhiBackendGemini || b == xiaozhiBackendGrok || b == xiaozhiBackendQwen
}

// xiaozhiBackendFor resolves set_enabled's backend: explicit "backend" wins;
// an identity_mode (older clients picking a Xiaozhi preset) means Xiaozhi;
// otherwise the current backend is kept. Xiaozhi is stored as "".
func xiaozhiBackendFor(current, arg, ident string) string {
	switch strings.ToLower(strings.TrimSpace(arg)) {
	case xiaozhiBackendPipeline:
		return xiaozhiBackendOpenAI
	case xiaozhiBackendOpenAI, xiaozhiBackendGemini, xiaozhiBackendGrok, xiaozhiBackendQwen:
		return strings.ToLower(strings.TrimSpace(arg))
	case xiaozhiBackendXiaozhi:
		return ""
	}
	if ident != "" {
		return ""
	}
	return current
}

// openAIModeFor: the openai.json mode a set_enabled backend asks for
// ("" = leave it alone).
func openAIModeFor(arg string) string {
	switch strings.ToLower(strings.TrimSpace(arg)) {
	case xiaozhiBackendPipeline:
		return openAIModePipeline
	case xiaozhiBackendOpenAI:
		return openAIModeRealtime
	}
	return ""
}

// xiaozhiCfgView adds openai_mode so the page can tell "OpenAI Realtime"
// from "Tự chọn AI" (both run as backend openai).
func xiaozhiCfgView(cfg XiaozhiCfg) map[string]interface{} {
	m := map[string]interface{}{}
	b, _ := json.Marshal(cfg)
	_ = json.Unmarshal(b, &m)
	m["openai_mode"] = loadOpenAICfg().Mode
	return m
}

func defaultXiaozhiCfg() XiaozhiCfg {
	return XiaozhiCfg{
		Enabled:               true,
		OTABaseURL:            "https://api.tenclass.net/",
		Endpoint:              "wss://api.tenclass.net/xiaozhi/v1/",
		ProtocolVersion:       1,
		AutoApplyOTAWebsocket: true,
		ConversationMode:      "continuous",
		IdleTimeoutSec:        20,
		TTSMode:               "xiaozhi",
		GameGoogleTTSVI:       true,
		GameGoogleTTSLang:     "vi",
		IdentityMode:          xiaozhiIdentityViPool,
		SelfControlResume:     true,
		TTSPlayback:           ttsPlaybackSmooth,
		TTSRXMode:             ttsRXModeCustom,
		TTSRXGain:             ttsRXDefault,
		TTSGainPct:            100,
	}
}

// ensureXiaozhiDefaults fills first-install blanks without wiping existing data.
func ensureXiaozhiDefaults(cfg *XiaozhiCfg) {
	if strings.TrimSpace(cfg.OTABaseURL) == "" {
		cfg.OTABaseURL = "https://api.tenclass.net/"
	} else {
		cfg.OTABaseURL = normalizeOTABaseURL(cfg.OTABaseURL)
	}
	cfg.AutoApplyOTAWebsocket = true
	if cfg.TTSMode != "xiaozhi" {
		cfg.TTSMode = "xiaozhi"
	}
	if cfg.ConversationMode == "" {
		cfg.ConversationMode = "continuous"
	}
	if cfg.IdleTimeoutSec <= 0 {
		cfg.IdleTimeoutSec = 20
	}
	if cfg.ProtocolVersion == 0 {
		cfg.ProtocolVersion = 1
	}
	// Always end-of-speech; migrate away from legacy fixed ~6s.
	cfg.ListenMode = xiaozhiListenVAD
	// Game Google TTS is always available; language picked in Games lobby.
	cfg.GameGoogleTTSVI = true
	if strings.TrimSpace(cfg.GameGoogleTTSLang) == "" {
		cfg.GameGoogleTTSLang = "vi"
	}
	if cfg.TTSPlayback == "" {
		cfg.TTSPlayback = ttsPlaybackSmooth
	}
	if cfg.TTSRXMode == "" {
		cfg.TTSRXMode = ttsRXModeCustom
	}
	if cfg.TTSRXMode == ttsRXModeCustom && cfg.TTSRXGain == 0 {
		// 0 is valid; only fill default when caller used zero-value fresh cfg.
		// loadXiaozhiCfg starts from defaultXiaozhiCfg (gain 84) so missing JSON
		// key keeps 84. Explicit 0 in JSON stays 0.
	}
	if cfg.TTSRXGain < ttsRXMin {
		cfg.TTSRXGain = ttsRXDefault
	}
	if cfg.TTSRXGain > ttsRXMax {
		cfg.TTSRXGain = ttsRXMax
	}
}

func loadXiaozhiCfg() (XiaozhiCfg, error) {
	cfg := defaultXiaozhiCfg()
	data, err := os.ReadFile(xiaozhiConfigPath)
	if err != nil {
		return cfg, err
	}
	data = bytes.TrimSpace(data)
	if err := json.Unmarshal(data, &cfg); err != nil {
		// Tolerate truncated files missing a final '}' (seen on robot writes).
		if !bytes.HasSuffix(data, []byte("}")) {
			if err2 := json.Unmarshal(append(data, '}'), &cfg); err2 == nil {
				_ = saveXiaozhiCfg(cfg) // rewrite a valid file
				return cfg, nil
			}
		}
		return cfg, err
	}
	return cfg, nil
}

func saveXiaozhiCfg(cfg XiaozhiCfg) error {
	if err := vars.MkdirAll(filepath.Dir(xiaozhiConfigPath)); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(xiaozhiConfigPath, data, 0644); err != nil {
		return err
	}
	syncXiaozhiListenVADFlag(cfg)
	return nil
}

// normalizeOTABaseURL ensures https scheme and trailing slash.
func normalizeOTABaseURL(u string) string {
	u = strings.TrimSpace(u)
	if u == "" {
		return u
	}
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		u = "https://" + u
	}
	if !strings.HasSuffix(u, "/") {
		u += "/"
	}
	return u
}

// genRandomMAC returns a random locally-administered unicast MAC (aa:bb:cc:dd:ee:ff).
// Used when Device ID is left blank — not the robot NIC MAC (user may have typed that before).
func genRandomMAC() string {
	var b [6]byte
	rand.Read(b[:])
	b[0] = (b[0] | 0x02) & 0xfe // locally administered, unicast
	return fmt.Sprintf("%02x:%02x:%02x:%02x:%02x:%02x", b[0], b[1], b[2], b[3], b[4], b[5])
}

// genUUIDv4 generates a random UUID v4 without external dependencies.
func genUUIDv4() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

const (
	xiaozhiIdentityViPool = "vi_pool"
	xiaozhiIdentityCustom = "custom"
	xiaozhiTenclassOTA    = "https://api.tenclass.net/"
	xiaozhiTenclassWSS    = "wss://api.tenclass.net/xiaozhi/v1/"
	xiaozhiSkipRotatePath = "/run/xiaozhi-skip-rotate"
)

var xiaozhiViPoolMACs = []string{
	"1c:db:d4:b5:73:3c",
	"58:a0:23:a6:fe:31",
	"a8:b5:44:dd:e3:cf",
	"1c:db:d4:b5:74:7c",
	"1c:db:d4:b5:6a:d8",
	"1c:db:d4:b5:74:54",
	"1c:db:d4:b5:72:ec",
	"1c:db:d4:b5:71:d4",
	"1c:db:d4:b5:74:d4",
	"1c:db:d4:a9:48:84",
	"1c:db:d4:a9:59:b4",
	"1c:db:d4:a9:5b:a0",
	"28:df:eb:02:6c:7d",
	"bc:fc:e7:8a:d8:06",
	"dc:b4:d9:0c:a4:9c",
	"dc:b4:d9:0c:a4:80",
	"dc:b4:d9:0c:a6:00",
	"dc:b4:d9:03:4e:f4",
	"dc:b4:d9:0c:a5:38",
	"dc:b4:d9:03:43:38",
}

func macInXiaozhiViPool(mac string) bool {
	mac = strings.ToLower(strings.TrimSpace(mac))
	for _, m := range xiaozhiViPoolMACs {
		if m == mac {
			return true
		}
	}
	return false
}

func isXiaozhiViPool(cfg XiaozhiCfg) bool {
	mode := strings.ToLower(strings.TrimSpace(cfg.IdentityMode))
	if mode == xiaozhiIdentityCustom {
		return false
	}
	if mode == xiaozhiIdentityViPool {
		return true
	}
	return mode == "" && macInXiaozhiViPool(cfg.DeviceID)
}

func applyXiaozhiViPoolDefaults(cfg *XiaozhiCfg) {
	cfg.IdentityMode = xiaozhiIdentityViPool
	cfg.OTABaseURL = xiaozhiTenclassOTA
	cfg.Endpoint = xiaozhiTenclassWSS
	cfg.AutoApplyOTAWebsocket = true
	cfg.TTSMode = "xiaozhi"
	if cfg.ConversationMode == "" {
		cfg.ConversationMode = "continuous"
	}
}

func pickXiaozhiPoolMAC(avoid string) string {
	avoid = strings.ToLower(strings.TrimSpace(avoid))
	n := len(xiaozhiViPoolMACs)
	if n == 0 {
		return genRandomMAC()
	}
	var b [1]byte
	_, _ = rand.Read(b[:])
	start := int(b[0]) % n
	for i := 0; i < n; i++ {
		mac := xiaozhiViPoolMACs[(start+i)%n]
		if mac != avoid {
			return mac
		}
	}
	return xiaozhiViPoolMACs[start]
}

func applyXiaozhiViPool(cfg *XiaozhiCfg) {
	applyXiaozhiViPoolDefaults(cfg)
	cfg.DeviceID = pickXiaozhiPoolMAC(cfg.DeviceID)
	cfg.ClientID = genUUIDv4()
	cfg.Token = ""
}

// ensureXiaozhiViPool switches to vi_pool, drawing a pool MAC when the current
// one belongs elsewhere (e.g. a course pool) — vic-cloud no longer restarts to
// rotate it at boot.
func ensureXiaozhiViPool(cfg *XiaozhiCfg) {
	if macInXiaozhiViPool(cfg.DeviceID) && strings.TrimSpace(cfg.ClientID) != "" {
		applyXiaozhiViPoolDefaults(cfg)
		return
	}
	applyXiaozhiViPool(cfg)
}

func markXiaozhiSkipRotate() {
	_ = os.WriteFile(xiaozhiSkipRotatePath, []byte("1"), 0644)
}

// vic-switchboard keeps its gateway datagram socket peered to the dead
// vic-cloud, so the new gateway gets EPERM (no :443) until it restarts too.
func restartVicCloud() {
	_ = exec.Command("/bin/systemctl", "restart", "vic-cloud", "vic-switchboard").Start()
}

// buildOTABody builds the JSON body sent to /xiaozhi/ota/ (ESP32-style).
func buildOTABody(deviceID, clientID string) []byte {
	hostname, _ := os.Hostname()
	payload := map[string]interface{}{
		"version":                2,
		"language":               "en-US",
		"mac_address":            deviceID,
		"uuid":                   clientID,
		"platform":               "linux",
		"arch":                   "arm",
		"hostname":               hostname,
		"minimum_free_heap_size": 0,
		"application": map[string]interface{}{
			"name":    "wire-os",
			"version": "1.0",
		},
		"board": map[string]interface{}{
			"type":   "wire-os",
			"name":   "vector",
			"vendor": "anki",
		},
	}
	b, _ := json.Marshal(payload)
	return b
}

// doOTAPost POSTs system info to {ota_base_url}xiaozhi/ota/ and returns the parsed response.
func doOTAPost(cfg XiaozhiCfg) (map[string]interface{}, error) {
	if cfg.DeviceID == "" || cfg.ClientID == "" {
		return nil, fmt.Errorf("device_id and client_id are required for OTA")
	}
	otaURL := cfg.OTABaseURL + "xiaozhi/ota/"
	body := buildOTABody(cfg.DeviceID, cfg.ClientID)

	req, err := http.NewRequest("POST", otaURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Device-Id", cfg.DeviceID)
	req.Header.Set("Client-Id", cfg.ClientID)
	req.Header.Set("User-Agent", "wire-os/1.0")
	req.Header.Set("Accept-Language", "en-US")
	req.Header.Set("Activation-Version", "1")

	c := &http.Client{Timeout: 20 * time.Second}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("OTA HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	var result map[string]interface{}
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, fmt.Errorf("OTA JSON: %w", err)
	}
	return result, nil
}

// applyWebsocketFromOTAResult updates endpoint/token from OTA response websocket block.
func applyWebsocketFromOTAResult(cfg *XiaozhiCfg, result map[string]interface{}) {
	ws, ok := result["websocket"].(map[string]interface{})
	if !ok {
		return
	}
	if u, ok := ws["url"].(string); ok && strings.TrimSpace(u) != "" {
		cfg.Endpoint = strings.TrimSpace(u)
	}
	if t, ok := ws["token"].(string); ok && strings.TrimSpace(t) != "" {
		cfg.Token = strings.TrimSpace(t)
	}
}

// Xiaozhi is the wired mod for Xiaozhi AI voice integration.
type Xiaozhi struct {
	vars.Modification
}

func NewXiaozhi() *Xiaozhi { return &Xiaozhi{} }

func (m *Xiaozhi) Name() string        { return "Xiaozhi" }
func (m *Xiaozhi) Description() string { return "Xiaozhi AI voice assistant integration." }
func (m *Xiaozhi) Load() error {
	StartAIConfigBackup()
	return nil
}

const weatherSettingsPath = "/data/data/com.anki.victor/persistent/xiaozhi/weather.json"

type weatherSettings struct {
	Enabled bool   `json:"enabled"`
	KeyMode string `json:"key_mode"`
	APIKey  string `json:"api_key"`
}

func loadWeatherSettings() weatherSettings {
	cfg := weatherSettings{KeyMode: "default"}
	data, err := os.ReadFile(weatherSettingsPath)
	if err != nil {
		return cfg
	}
	_ = json.Unmarshal(data, &cfg)
	if cfg.KeyMode != "custom" {
		cfg.KeyMode = "default"
	}
	return cfg
}

func saveWeatherSettings(cfg weatherSettings) error {
	if err := os.MkdirAll(filepath.Dir(weatherSettingsPath), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(weatherSettingsPath, data, 0600)
}

const clockSettingsPath = "/data/data/com.anki.victor/persistent/xiaozhi/clock.json"

type clockSettings struct {
	Enabled bool `json:"enabled"`
}

func loadClockSettings() clockSettings {
	var cfg clockSettings
	data, err := os.ReadFile(clockSettingsPath)
	if err != nil {
		return cfg
	}
	_ = json.Unmarshal(data, &cfg)
	return cfg
}

func saveClockSettings(cfg clockSettings) error {
	if err := os.MkdirAll(filepath.Dir(clockSettingsPath), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(clockSettingsPath, data, 0600)
}

func weatherSettingsView(cfg weatherSettings) map[string]interface{} {
	key := ""
	if cfg.KeyMode == "custom" {
		key = cfg.APIKey
	}
	return map[string]interface{}{
		"enabled":        cfg.Enabled,
		"key_mode":       cfg.KeyMode,
		"api_key":        key,
		"has_custom_key": strings.TrimSpace(cfg.APIKey) != "",
	}
}

func (m *Xiaozhi) HTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case vars.IsEndpoint(r, "set_weather_settings"):
		cfg := loadWeatherSettings()
		if v := strings.TrimSpace(r.FormValue("enabled")); v != "" {
			cfg.Enabled = v == "true" || v == "1" || v == "on"
		}
		if v := strings.TrimSpace(r.FormValue("key_mode")); v != "" {
			if v == "custom" {
				cfg.KeyMode = "custom"
			} else {
				cfg.KeyMode = "default"
			}
		}
		if cfg.KeyMode == "custom" {
			cfg.APIKey = strings.TrimSpace(r.FormValue("api_key"))
		}
		if err := saveWeatherSettings(cfg); err != nil {
			vars.HTTPError(w, r, "save failed: "+err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status":   "success",
			"settings": weatherSettingsView(cfg),
		})
		return

	case vars.IsEndpoint(r, "weather_settings"):
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(weatherSettingsView(loadWeatherSettings()))
		return

	case vars.IsEndpoint(r, "set_clock_settings"):
		cfg := loadClockSettings()
		if v := strings.TrimSpace(r.FormValue("enabled")); v != "" {
			cfg.Enabled = v == "true" || v == "1" || v == "on"
		}
		if err := saveClockSettings(cfg); err != nil {
			vars.HTTPError(w, r, "save failed: "+err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status":   "success",
			"settings": cfg,
		})
		return

	case vars.IsEndpoint(r, "clock_settings"):
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(loadClockSettings())
		return

	case vars.IsEndpoint(r, "get"):
		cfg, err := loadXiaozhiCfg()
		if err != nil {
			cfg = defaultXiaozhiCfg()
		}
		ensureXiaozhiDefaults(&cfg)
		if isXiaozhiViPool(cfg) && strings.TrimSpace(cfg.IdentityMode) == "" {
			cfg.IdentityMode = xiaozhiIdentityViPool
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(xiaozhiCfgView(cfg))

	case vars.IsEndpoint(r, "save"):
		cfg, _ := loadXiaozhiCfg()
		ensureXiaozhiDefaults(&cfg)
		before := cfg
		ident := strings.ToLower(strings.TrimSpace(r.FormValue("identity_mode")))
		if ident == "" {
			ident = strings.ToLower(strings.TrimSpace(cfg.IdentityMode))
		}
		if ident == xiaozhiIdentityViPool || (ident == "" && isXiaozhiViPool(cfg)) {
			ensureXiaozhiViPool(&cfg)
		} else if ident == xiaozhiIdentityCourse {
			applyXiaozhiCourseIdentity(&cfg, false)
		} else {
			cfg.IdentityMode = xiaozhiIdentityCustom
			if v := r.FormValue("ota_base_url"); v != "" {
				cfg.OTABaseURL = normalizeOTABaseURL(v)
			}
			if v := strings.TrimSpace(r.FormValue("device_id")); v == "" {
				// A cleared MAC means a fresh identity: the server blocks a reused client ID.
				cfg.DeviceID = genRandomMAC()
				cfg.ClientID = genUUIDv4()
				cfg.Token = ""
			} else {
				cfg.DeviceID = v
				if c := strings.TrimSpace(r.FormValue("client_id")); c == "" {
					cfg.ClientID = genUUIDv4()
				} else {
					cfg.ClientID = c
				}
			}
		}
		if v := r.FormValue("enabled"); v != "" {
			cfg.Enabled = v == "true" || v == "1" || v == "on"
		}
		cfg.AutoApplyOTAWebsocket = true
		if v := r.FormValue("idle_timeout_sec"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				cfg.IdleTimeoutSec = n
			}
		}
		cfg.TTSMode = "xiaozhi"
		if v := strings.TrimSpace(r.FormValue("conversation_mode")); validXiaozhiConvMode(v) {
			cfg.ConversationMode = v
		}
		if v := strings.TrimSpace(r.FormValue("gate_rms")); v != "" {
			if n, err := strconv.Atoi(v); err == nil {
				cfg.GateRMS = clampXiaozhiGateRMS(n)
			}
		}
		cfg.GameGoogleTTSVI = true
		if err := saveXiaozhiCfg(cfg); err != nil {
			vars.HTTPError(w, r, "save failed: "+err.Error())
			return
		}
		syncXiaozhiConversationFlags(cfg.ConversationMode)
		applied := false
		if xiaozhiConnectionChanged(before, cfg) {
			applied = applyVicCloudConfig()
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status":  "success",
			"config":  cfg,
			"applied": applied,
		})
		return

	case vars.IsEndpoint(r, "generate_code"):
		cfg, _ := loadXiaozhiCfg()
		ensureXiaozhiDefaults(&cfg)
		if cfg.DeviceID == "" {
			cfg.DeviceID = genRandomMAC()
		}
		if cfg.ClientID == "" {
			cfg.ClientID = genUUIDv4()
		}
		result, err := doOTAPost(cfg)
		if err != nil {
			vars.HTTPError(w, r, err.Error())
			return
		}
		code := ""
		if act, ok := result["activation"].(map[string]interface{}); ok {
			if c, ok := act["code"].(string); ok {
				code = c
			}
		}
		// Always auto-apply websocket url + token from OTA.
		before := cfg
		applyWebsocketFromOTAResult(&cfg, result)
		saveXiaozhiCfg(cfg)
		if xiaozhiConnectionChanged(before, cfg) {
			applyVicCloudConfig()
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"code":      code,
			"device_id": cfg.DeviceID,
			"client_id": cfg.ClientID,
			"endpoint":  cfg.Endpoint,
		})

	case vars.IsEndpoint(r, "refresh"):
		cfg, err := loadXiaozhiCfg()
		if err != nil {
			vars.HTTPError(w, r, "config load: "+err.Error())
			return
		}
		ensureXiaozhiDefaults(&cfg)
		result, err := doOTAPost(cfg)
		if err != nil {
			vars.HTTPError(w, r, err.Error())
			return
		}
		before := cfg
		applyWebsocketFromOTAResult(&cfg, result)
		saveXiaozhiCfg(cfg)
		if xiaozhiConnectionChanged(before, cfg) {
			applyVicCloudConfig()
		}
		vars.HTTPSuccess(w, r)

	// set_enabled: Xiaozhi ↔ Vosk mode / identity preset switch, applied by
	// vic-cloud in place (Vosk is loaded lazily / unloaded there).
	case vars.IsEndpoint(r, "set_enabled"):
		cfg, _ := loadXiaozhiCfg()
		ensureXiaozhiDefaults(&cfg)
		v := strings.TrimSpace(r.FormValue("enabled"))
		if v == "" {
			vars.HTTPError(w, r, "enabled required")
			return
		}
		want := v == "true" || v == "1" || v == "on"
		ident := strings.ToLower(strings.TrimSpace(r.FormValue("identity_mode")))
		backend := xiaozhiBackendFor(cfg.Backend, r.FormValue("backend"), ident)
		backendChanged := want && backend != cfg.Backend
		if want {
			cfg.Backend = backend
		}
		if want && isDirectAPIBackend(backend) {
			// OpenAI / Gemini keep the Xiaozhi identity untouched (no OTA / pool change).
			ident = strings.ToLower(strings.TrimSpace(cfg.IdentityMode))
		} else if want && ident == "" {
			if isXiaozhiViPool(cfg) || strings.TrimSpace(cfg.IdentityMode) == "" {
				ident = xiaozhiIdentityViPool
			} else {
				ident = xiaozhiIdentityCustom
			}
		}
		prevIdent := strings.ToLower(strings.TrimSpace(cfg.IdentityMode))
		changed := cfg.Enabled != want || backendChanged
		identChanged := want && ident != "" && ident != prevIdent
		cfg.Enabled = want
		cfg.AutoApplyOTAWebsocket = true
		if want && !isDirectAPIBackend(cfg.Backend) {
			if ident == xiaozhiIdentityViPool {
				ensureXiaozhiViPool(&cfg)
			} else if ident == xiaozhiIdentityCourse {
				applyXiaozhiCourseIdentity(&cfg, identChanged)
			} else {
				cfg.IdentityMode = xiaozhiIdentityCustom
				if cfg.DeviceID == "" {
					cfg.DeviceID = genRandomMAC()
				}
				if cfg.ClientID == "" {
					cfg.ClientID = genUUIDv4()
				}
				if result, err := doOTAPost(cfg); err == nil {
					applyWebsocketFromOTAResult(&cfg, result)
				}
			}
		}
		if err := saveXiaozhiCfg(cfg); err != nil {
			vars.HTTPError(w, r, "save failed: "+err.Error())
			return
		}
		if mode := openAIModeFor(r.FormValue("backend")); want && mode != "" {
			ocfg := loadOpenAICfg()
			if ocfg.Mode != mode {
				ocfg.Mode = mode
				if err := saveOpenAICfg(ocfg); err != nil {
					vars.HTTPError(w, r, "save failed: "+err.Error())
					return
				}
				changed = true
			}
		}
		applied, restarted := false, false
		if changed || identChanged {
			applied = applyVicCloudConfig()
			restarted = !applied
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status":    "success",
			"config":    xiaozhiCfgView(cfg),
			"applied":   applied,
			"restarted": restarted,
		})
		return

	case vars.IsEndpoint(r, "renew_pool"):
		cfg, _ := loadXiaozhiCfg()
		ensureXiaozhiDefaults(&cfg)
		applyXiaozhiViPool(&cfg)
		cfg.Enabled = true
		if result, err := doOTAPost(cfg); err == nil {
			applyWebsocketFromOTAResult(&cfg, result)
		}
		if err := saveXiaozhiCfg(cfg); err != nil {
			vars.HTTPError(w, r, "save failed: "+err.Error())
			return
		}
		applied := applyVicCloudConfig()
		if !applied {
			// Restart fallback: keep the MAC just picked instead of rotating at boot.
			markXiaozhiSkipRotate()
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status":    "success",
			"config":    cfg,
			"applied":   applied,
			"restarted": !applied,
		})
		return

	case vars.IsEndpoint(r, "courses"):
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"courses": xzCourses})
		return

	// set_course: English-teaching lesson (course, voice, book, unit, student
	// name). Course/voice changes draw a new pool MAC and re-apply vic-cloud
	// (robot greets); book/unit/name are read live by the MCP tools.
	case vars.IsEndpoint(r, "set_course"):
		cfg, _ := loadXiaozhiCfg()
		ensureXiaozhiDefaults(&cfg)
		var u xzCourseUpdate
		intArg := func(name string) *int {
			v := strings.TrimSpace(r.FormValue(name))
			if v == "" {
				return nil
			}
			n, err := strconv.Atoi(v)
			if err != nil {
				return nil
			}
			return &n
		}
		u.Idx, u.Voice, u.Book, u.Unit = intArg("course_idx"), intArg("voice"), intArg("book"), intArg("unit")
		if _, ok := r.Form["student_name"]; ok {
			name := r.FormValue("student_name")
			u.StudentName = &name
		}
		before := cfg
		identityChanged := applyXiaozhiCourseUpdate(&cfg, u)
		if !identityChanged && xiaozhiConnectionChanged(before, cfg) {
			identityChanged = true
		}
		// vic-cloud runs the OTA check for the new MAC when it applies.
		if err := saveXiaozhiCfg(cfg); err != nil {
			vars.HTTPError(w, r, "save failed: "+err.Error())
			return
		}
		applied := false
		if identityChanged {
			applied = applyVicCloudConfig()
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status":           "success",
			"config":           cfg,
			"identity_changed": identityChanged,
			"applied":          applied,
		})
		return

	case vars.IsEndpoint(r, "set_game_google_tts_vi"):
		// Kept for old clients — Google game TTS is always on.
		cfg, _ := loadXiaozhiCfg()
		ensureXiaozhiDefaults(&cfg)
		cfg.GameGoogleTTSVI = true
		if lang := strings.TrimSpace(r.FormValue("lang")); lang != "" {
			cfg.GameGoogleTTSLang = normalizeGoogleTTSLang(lang)
		}
		if err := saveXiaozhiCfg(cfg); err != nil {
			vars.HTTPError(w, r, "save failed: "+err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status": "success",
			"config": cfg,
		})
		return

	case vars.IsEndpoint(r, "set_conversation_mode"):
		mode := strings.ToLower(strings.TrimSpace(r.FormValue("mode")))
		if !validXiaozhiConvMode(mode) {
			vars.HTTPError(w, r, "mode must be continuous, stand, single, ambient, open, or gate")
			return
		}
		cfg, _ := loadXiaozhiCfg()
		ensureXiaozhiDefaults(&cfg)
		cfg.ConversationMode = mode
		if v := strings.TrimSpace(r.FormValue("rms")); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil {
				vars.HTTPError(w, r, "rms must be a number")
				return
			}
			cfg.GateRMS = clampXiaozhiGateRMS(n)
		}
		if mode == "gate" && cfg.GateRMS == 0 {
			cfg.GateRMS = xiaozhiGateRMSDefault
		}
		if err := saveXiaozhiCfg(cfg); err != nil {
			vars.HTTPError(w, r, "save failed: "+err.Error())
			return
		}
		syncXiaozhiConversationFlags(mode)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status": "success",
			"config": xiaozhiCfgView(cfg),
		})
		return

	case vars.IsEndpoint(r, "set_listen_mode"):
		// Fixed ~6s removed — only vad remains (accept "vad" or empty; reject others).
		mode := strings.ToLower(strings.TrimSpace(r.FormValue("mode")))
		if mode != "" && mode != xiaozhiListenVAD {
			vars.HTTPError(w, r, "listen mode is always vad (fixed ~6s removed)")
			return
		}
		cfg, _ := loadXiaozhiCfg()
		ensureXiaozhiDefaults(&cfg)
		cfg.ListenMode = xiaozhiListenVAD
		if err := saveXiaozhiCfg(cfg); err != nil {
			vars.HTTPError(w, r, "save failed: "+err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status": "success",
			"config": cfg,
		})
		return

	// follow_view: live face/body boxes and follow action written by vic-engine
	// to /tmp/wireos-follow-view.json. live is true only while that file is at most 2 seconds old.
	case vars.IsEndpoint(r, "follow_view"):
		cfg, _ := loadXiaozhiCfg()
		ensureXiaozhiDefaults(&cfg)
		out := map[string]interface{}{
			"enabled":  cfg.FollowPerson,
			"live":     false,
			"stale":    true,
			"active":   false,
			"imgW":     640,
			"imgH":     360,
			"faces":    []interface{}{},
			"people":   []interface{}{},
			"sees":     "none",
			"seesFace": false,
			"seesBody": false,
			"action":   "wait",
		}
		const viewPath = "/tmp/wireos-follow-view.json"
		if data, err := os.ReadFile(viewPath); err == nil {
			var view map[string]interface{}
			if json.Unmarshal(data, &view) == nil {
				for k, v := range view {
					out[k] = v
				}
			}
			if info, statErr := os.Stat(viewPath); statErr == nil {
				fresh := time.Since(info.ModTime()) <= 2*time.Second
				out["live"] = fresh
				out["stale"] = !fresh
			}
		}
		out["enabled"] = cfg.FollowPerson
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(out)
		return

	// set_follow_person: vic-engine reads follow_person from xiaozhi.json about every 0.5 s.
	// Default off. Takes effect without a restart. Only this key is meant to change here.
	case vars.IsEndpoint(r, "set_follow_person"):
		v := strings.TrimSpace(r.FormValue("enabled"))
		if v == "" {
			vars.HTTPError(w, r, "enabled required")
			return
		}
		cfg, _ := loadXiaozhiCfg()
		ensureXiaozhiDefaults(&cfg)
		cfg.FollowPerson = v == "true" || v == "1" || v == "on"
		if err := saveXiaozhiCfg(cfg); err != nil {
			vars.HTTPError(w, r, "save failed: "+err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status": "success",
			"config": cfg,
		})
		return

	// set_face_greet: vic-cloud reads face_greet from disk when a person
	// arrives, so no reload (which would itself greet) is needed.
	case vars.IsEndpoint(r, "set_face_greet"):
		v := strings.TrimSpace(r.FormValue("enabled"))
		every := strings.TrimSpace(r.FormValue("every_min"))
		if v == "" && every == "" {
			vars.HTTPError(w, r, "enabled or every_min required")
			return
		}
		cfg, _ := loadXiaozhiCfg()
		ensureXiaozhiDefaults(&cfg)
		if v != "" {
			cfg.FaceGreet = v == "true" || v == "1" || v == "on"
		}
		if every != "" {
			n, err := strconv.Atoi(every)
			if err != nil || n < 0 || n > faceGreetEveryMaxMin {
				vars.HTTPError(w, r, fmt.Sprintf("every_min must be 0-%d", faceGreetEveryMaxMin))
				return
			}
			cfg.FaceGreetEveryMin = &n
		}
		if err := saveXiaozhiCfg(cfg); err != nil {
			vars.HTTPError(w, r, "save failed: "+err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status": "success",
			"config": cfg,
		})
		return

	// set_tts_playback is kept for older clients. Playback always uses smooth.
	case vars.IsEndpoint(r, "set_tts_playback"):
		cfg, _ := loadXiaozhiCfg()
		ensureXiaozhiDefaults(&cfg)
		cfg.TTSPlayback = ttsPlaybackSmooth
		if err := saveXiaozhiCfg(cfg); err != nil {
			vars.HTTPError(w, r, "save failed: "+err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status": "success",
			"config": cfg,
		})
		return

	// set_self_control_resume: after AI self-control finishes, detect + reopen mic.
	// vic-cloud reads self_control_resume on the next arm/done (LoadConfig).
	case vars.IsEndpoint(r, "set_self_control_immediate"):
		v := strings.TrimSpace(r.FormValue("enabled"))
		if v == "" {
			vars.HTTPError(w, r, "enabled required")
			return
		}
		cfg, _ := loadXiaozhiCfg()
		ensureXiaozhiDefaults(&cfg)
		cfg.SelfControlImmediate = v == "true" || v == "1" || v == "on"
		if err := saveXiaozhiCfg(cfg); err != nil {
			vars.HTTPError(w, r, "save failed: "+err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status": "success",
			"config": cfg,
		})
		return

	case vars.IsEndpoint(r, "set_self_control_resume"):
		v := strings.TrimSpace(r.FormValue("enabled"))
		if v == "" {
			vars.HTTPError(w, r, "enabled required")
			return
		}
		cfg, _ := loadXiaozhiCfg()
		ensureXiaozhiDefaults(&cfg)
		cfg.SelfControlResume = v == "true" || v == "1" || v == "on"
		if err := saveXiaozhiCfg(cfg); err != nil {
			vars.HTTPError(w, r, "save failed: "+err.Error())
			return
		}
		if !cfg.SelfControlResume {
			_ = os.Remove("/run/vic-cloud/ai-self-control-pending")
			_ = os.Remove("/run/vic-cloud/intent-done")
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status": "success",
			"config": cfg,
		})
		return

	// set_silence_prompt: 0 = off; 10..50 = quiet seconds before a nudge.
	// vic-cloud reads silence_prompt_sec on the next listen (LoadConfig).
	case vars.IsEndpoint(r, "set_silence_prompt"):
		secStr := strings.TrimSpace(r.FormValue("sec"))
		if secStr == "" {
			vars.HTTPError(w, r, "sec required (0 or 10-50)")
			return
		}
		n, err := strconv.Atoi(secStr)
		if err != nil || (n != 0 && (n < silencePromptMinSec || n > silencePromptMaxSec)) {
			vars.HTTPError(w, r, fmt.Sprintf("sec must be 0 or %d-%d", silencePromptMinSec, silencePromptMaxSec))
			return
		}
		cfg, _ := loadXiaozhiCfg()
		ensureXiaozhiDefaults(&cfg)
		cfg.SilencePromptSec = n
		if err := saveXiaozhiCfg(cfg); err != nil {
			vars.HTTPError(w, r, "save failed: "+err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status": "success",
			"config": cfg,
		})
		return

	// set_tts_gain: vic-cloud reloads xiaozhi.json at the next turn.
	case vars.IsEndpoint(r, "set_tts_gain"):
		pct, err := strconv.Atoi(strings.TrimSpace(r.FormValue("pct")))
		if err != nil || pct < ttsGainMinPct || pct > ttsGainMaxPct {
			vars.HTTPError(w, r, fmt.Sprintf("pct must be %d-%d", ttsGainMinPct, ttsGainMaxPct))
			return
		}
		cfg, _ := loadXiaozhiCfg()
		ensureXiaozhiDefaults(&cfg)
		cfg.TTSGainPct = pct
		if err := saveXiaozhiCfg(cfg); err != nil {
			vars.HTTPError(w, r, "save failed: "+err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status": "success",
			"config": xiaozhiCfgView(cfg),
		})
		return

	// set_tts_rx: chat RX ceiling — fixed84 (legacy) or custom 0–124.
	case vars.IsEndpoint(r, "set_tts_rx"):
		mode := strings.ToLower(strings.TrimSpace(r.FormValue("mode")))
		if mode != ttsRXModeFixed84 && mode != ttsRXModeCustom {
			vars.HTTPError(w, r, "mode must be fixed84 or custom")
			return
		}
		cfg, _ := loadXiaozhiCfg()
		ensureXiaozhiDefaults(&cfg)
		cfg.TTSRXMode = mode
		if mode == ttsRXModeCustom {
			gStr := strings.TrimSpace(r.FormValue("gain"))
			if gStr != "" {
				g, err := strconv.Atoi(gStr)
				if err != nil || g < ttsRXMin || g > ttsRXMax {
					vars.HTTPError(w, r, fmt.Sprintf("gain must be %d-%d", ttsRXMin, ttsRXMax))
					return
				}
				cfg.TTSRXGain = g
			} else if cfg.TTSRXGain == 0 {
				cfg.TTSRXGain = ttsRXDefault
			}
		}
		if err := saveXiaozhiCfg(cfg); err != nil {
			vars.HTTPError(w, r, "save failed: "+err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status": "success",
			"config": xiaozhiCfgView(cfg),
		})
		return

	case vars.IsEndpoint(r, "set_music"):
		source := strings.ToLower(strings.TrimSpace(r.FormValue("source")))
		if source != xiaozhiMusicServer && source != xiaozhiMusicYouTube {
			vars.HTTPError(w, r, "source must be server or youtube")
			return
		}
		cfg, _ := loadXiaozhiCfg()
		ensureXiaozhiDefaults(&cfg)
		cfg.MusicSource = source
		cfg.MusicServerURL = normalizeMusicServerURL(r.FormValue("url"))
		if err := saveXiaozhiCfg(cfg); err != nil {
			vars.HTTPError(w, r, "save failed: "+err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status": "success",
			"config": cfg,
		})
		return

	case vars.IsEndpoint(r, "test_music_server"):
		base := strings.TrimSpace(r.FormValue("url"))
		if base == "" {
			cfg, _ := loadXiaozhiCfg()
			base = cfg.MusicServerURL
		}
		query := strings.TrimSpace(r.FormValue("q"))
		if query == "" {
			query = "Lac Troi Son Tung"
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(testMusicServer(normalizeMusicServerURL(base), query))
		return

	case vars.IsEndpoint(r, "set_game_google_tts_lang"):
		cfg, _ := loadXiaozhiCfg()
		ensureXiaozhiDefaults(&cfg)
		lang := strings.TrimSpace(r.FormValue("lang"))
		if lang == "" {
			vars.HTTPError(w, r, "lang required")
			return
		}
		cfg.GameGoogleTTSVI = true
		cfg.GameGoogleTTSLang = normalizeGoogleTTSLang(lang)
		if err := saveXiaozhiCfg(cfg); err != nil {
			vars.HTTPError(w, r, "save failed: "+err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status": "success",
			"config": cfg,
		})
		return

	case vars.IsEndpoint(r, "unpair"):
		// Deprecated: unbind on xiaozhi.me. Kept for old clients; clears local token only.
		cfg, err := loadXiaozhiCfg()
		if err != nil {
			vars.HTTPError(w, r, "config load: "+err.Error())
			return
		}
		cfg.Token = ""
		saveXiaozhiCfg(cfg)
		vars.HTTPSuccess(w, r)

	default:
		vars.HTTPError(w, r, "unknown endpoint")
	}
}
