package mods

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/digital-dream-labs/vector-go-sdk/pkg/vectorpb"
	"github.com/os-vector/wired/vars"
)

var ctx context.Context

type JdocSettings struct {
	vars.Modification
}

func NewJdocSettings() *JdocSettings {
	return &JdocSettings{}
}

func (modu *JdocSettings) Name() string {
	return "JdocSettings"
}

func (modu *JdocSettings) Description() string {
	return "A couple settings in case you are using the WireOS servers."
}

func (modu *JdocSettings) Load() error {
	ctx = context.Background()
	// Boot: sync codec gain to persisted master_volume so Mute stays silent
	// across reboot (power-off / Wwise SFX), without waiting for UI.
	applySpeakerGainForMasterVolume(readMasterVolumeFromDisk())
	return nil
}

func (m *JdocSettings) HTTP(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.URL.Path, "/api/mods/JdocSettings/") {
		return
	}
	switch strings.TrimPrefix(r.URL.Path, "/api/mods/JdocSettings/") {
	case "setLocation":
		location := r.FormValue("location")
		err := setLocation(location)
		if err != nil {
			vars.HTTPError(w, r, err.Error())
			return
		}
	case "setTimezone":
		timezone := r.FormValue("timezone")
		err := setTimezone(timezone)
		if err != nil {
			vars.HTTPError(w, r, err.Error())
			return
		}
	case "setFahrenheit":
		temp := r.FormValue("temp")
		if temp == "" {
			temp = r.FormValue("t")
		}
		var gib bool
		if temp == "f" {
			gib = true
		} else {
			gib = false
		}
		err := setFahrenheit(gib)
		if err != nil {
			vars.HTTPError(w, r, err.Error())
			return
		}
	case "getVolume":
		vol, err := getMasterVolume()
		if err != nil {
			vars.HTTPError(w, r, err.Error())
			return
		}
		fmt.Fprintf(w, "%d", vol)
		return
	case "setVolume":
		level := r.FormValue("level")
		if level == "" {
			vars.HTTPError(w, r, "empty level")
			return
		}
		if err := setMasterVolume(level); err != nil {
			vars.HTTPError(w, r, err.Error())
			return
		}
	case "getWallyFreeplay":
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]bool{"enabled": readWallyFreeplay()})
		return
	case "setWallyFreeplay":
		on := strings.TrimSpace(r.FormValue("enabled"))
		if on != "1" && on != "0" && on != "true" && on != "false" {
			vars.HTTPError(w, r, "enabled must be 1 or 0")
			return
		}
		if err := writeWallyFreeplay(on == "1" || on == "true"); err != nil {
			vars.HTTPError(w, r, err.Error())
			return
		}
	case "getEyeStyle":
		style := readEyeStyle()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"style": style})
		return
	case "setEyeStyle":
		style := strings.TrimSpace(r.FormValue("style"))
		if style != "wireos" && style != "wally" {
			vars.HTTPError(w, r, "style must be wireos or wally")
			return
		}
		if err := writeEyeStyle(style); err != nil {
			vars.HTTPError(w, r, err.Error())
			return
		}
	case "getEyeColor":
		ec, err := getEyeColorSetting()
		if err != nil {
			vars.HTTPError(w, r, err.Error())
			return
		}
		b, _ := json.Marshal(ec)
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
		return
	case "setEyeColor":
		preset := r.FormValue("preset")
		if preset == "" {
			vars.HTTPError(w, r, "empty preset")
			return
		}
		if err := setPresetEyeColor(preset); err != nil {
			vars.HTTPError(w, r, err.Error())
			return
		}
	case "setCustomEyeColor":
		hue := r.FormValue("hue")
		sat := r.FormValue("saturation")
		if hue == "" || sat == "" {
			vars.HTTPError(w, r, "hue and saturation required (0..1)")
			return
		}
		if err := setCustomEyeColor(hue, sat); err != nil {
			vars.HTTPError(w, r, err.Error())
			return
		}
	case "getLocation":
		location, err := getLocation()
		if err != nil {
			vars.HTTPError(w, r, err.Error())
			return
		}
		w.Write([]byte(location))
		return
	case "getTimezone":
		timezone, err := getTimezone()
		if err != nil {
			vars.HTTPError(w, r, err.Error())
			return
		}
		w.Write([]byte(timezone))
		return
	case "getFahrenheit":
		temp, err := getFahrenheit()
		if err != nil {
			vars.HTTPError(w, r, err.Error())
			return
		}
		var ret string = "c"
		if temp {
			ret = "f"
		}
		w.Write([]byte(ret))
		return
	case "getLocale":
		locale, err := getLocale()
		if err != nil {
			vars.HTTPError(w, r, err.Error())
			return
		}
		w.Write([]byte(locale))
		return
	case "setLocale":
		locale := r.FormValue("locale")
		if err := setLocale(locale); err != nil {
			vars.HTTPError(w, r, err.Error())
			return
		}
	default:
		vars.HTTPError(w, r, "404 not found")
	}
	vars.HTTPSuccess(w, r)
}

const wallyFreeplayPath = "/data/data/com.anki.victor/persistent/wireos/wally_freeplay"

// readWallyFreeplay returns the saved switch. A missing file means the free-play moments are on.
func readWallyFreeplay() bool {
	data, err := os.ReadFile(wallyFreeplayPath)
	if err != nil {
		return true
	}
	v := strings.TrimSpace(string(data))
	return v != "0" && v != "off"
}

func writeWallyFreeplay(on bool) error {
	if err := os.MkdirAll("/data/data/com.anki.victor/persistent/wireos", 0755); err != nil {
		return err
	}
	val := "0\n"
	if on {
		val = "1\n"
	}
	return os.WriteFile(wallyFreeplayPath, []byte(val), 0644)
}

const eyeStylePath = "/data/data/com.anki.victor/persistent/wireos/eye_style"

// readEyeStyle returns the saved eye style. Missing or unknown files mean the current WireOS eyes.
func readEyeStyle() string {
	data, err := os.ReadFile(eyeStylePath)
	if err != nil {
		return "wireos"
	}
	if strings.TrimSpace(string(data)) == "wally" {
		return "wally"
	}
	return "wireos"
}

// writeEyeStyle saves wireos or wally. vic-anim rereads the file about once a second.
// This does not change the robot eye color.
func writeEyeStyle(style string) error {
	if err := os.MkdirAll("/data/data/com.anki.victor/persistent/wireos", 0755); err != nil {
		return err
	}
	return os.WriteFile(eyeStylePath, []byte(style+"\n"), 0644)
}

func setLocation(location string) error {
	if location == "" {
		return errors.New("empty location")
	}
	return setSettingSDKstring("default_location", location)
}

func setTimezone(timezone string) error {
	if timezone == "" {
		return errors.New("empty time zone")
	}
	return setSettingSDKstring("time_zone", timezone)
}

func setFahrenheit(isF bool) error {
	return setSettingSDKintbool("temp_is_fahrenheit", fmt.Sprint(isF))
}

// Locales that have Sensory THF "Hey Vector" models in micTriggerConfig.json.
var allowedLocales = map[string]bool{
	"en-US": true,
	"en-GB": true,
	"en-AU": true,
	"fr-FR": true,
	"de-DE": true,
}

func setLocale(locale string) error {
	locale = strings.TrimSpace(locale)
	if locale == "" {
		return errors.New("empty locale")
	}
	if !allowedLocales[locale] {
		return fmt.Errorf("unsupported locale %q (use en-US, en-GB, en-AU, fr-FR, de-DE)", locale)
	}
	return setSettingSDKstring("locale", locale)
}

func getLocale() (string, error) {
	doc, err := pullRobotSettings()
	if err != nil {
		return "", err
	}
	if doc.Locale == "" {
		return "en-AU", nil
	}
	return doc.Locale, nil
}

type eyeColorSettingResponse struct {
	IsCustom         bool    `json:"iscustom"`
	Preset           int     `json:"preset"`
	CustomHue        float32 `json:"hue"`
	CustomSaturation float32 `json:"saturation"`
}

func getMasterVolume() (int, error) {
	doc, err := pullRobotSettings()
	if err != nil {
		return 0, err
	}
	return doc.MasterVolume, nil
}

func setMasterVolume(level string) error {
	n, _ := strconv.Atoi(level)
	// Always drive RX gain first so Mute/Low work even if gateway/cloud is down.
	applySpeakerGainForMasterVolume(n)
	if err := setSettingSDKintbool("master_volume", level); err != nil {
		return err
	}
	// Re-apply after SDK/engine (old engine may have forced 84).
	applySpeakerGainForMasterVolume(n)
	return nil
}

// masterVolumeToRxGain maps Vector master_volume (0–5) onto RX Digital Volume.
// Hardware gain is required because Wwise Robot_Vic_Volume GameState alone is
// leaky for anim-local intent/SFX on WireOS. MM1 stays On (never Off for mute).
func masterVolumeToRxGain(level int) int {
	switch level {
	case 0: // MUTE
		return 0
	case 1: // LOW
		return 52
	case 2: // MEDIUM_LOW
		return 62
	case 3: // MEDIUM
		return 72
	case 4: // MEDIUM_HIGH
		return 78
	case 5: // HIGH
		return 84
	default:
		if level < 0 {
			return 0
		}
		return 84
	}
}

// Keep Wwise MultiMedia1 enabled and set RX gain for the master_volume level.
// Do not mute by toggling MM1 Off — AkAlsaSink then fails open (Device busy)
// and system SFX stay silent after raising volume until vic-anim restart.
func applySpeakerGainForMasterVolume(level int) {
	gain := strconv.Itoa(masterVolumeToRxGain(level))
	cmd := "/anki/bin/wireos-speaker-gain"
	if _, err := os.Stat(cmd); err != nil {
		_ = exec.Command("/usr/bin/tinymix", "set", "PRI_MI2S_RX Audio Mixer MultiMedia1", "1").Run()
		for _, ctl := range []string{"RX1 Digital Volume", "RX2 Digital Volume", "RX3 Digital Volume"} {
			_ = exec.Command("/usr/bin/tinymix", "set", ctl, gain).Run()
		}
		return
	}
	_ = exec.Command(cmd, gain).Run()
}

func readMasterVolumeFromDisk() int {
	const path = "/data/data/com.anki.victor/persistent/jdocs/vic.RobotSettings.json"
	b, err := os.ReadFile(path)
	if err != nil {
		return 1 // default LOW-ish; don't force mute on read error
	}
	// On-robot JSON nests settings under "jdoc". A flat unmarshal succeeds
	// with master_volume 0 and boots the speaker muted even when the saved
	// level is not mute.
	if strings.Contains(string(b), `"jdoc"`) {
		var wrap struct {
			Jdoc struct {
				MasterVolume *int `json:"master_volume"`
			} `json:"jdoc"`
		}
		if err := json.Unmarshal(b, &wrap); err == nil && wrap.Jdoc.MasterVolume != nil {
			return *wrap.Jdoc.MasterVolume
		}
	}
	var flat struct {
		MasterVolume *int `json:"master_volume"`
	}
	if err := json.Unmarshal(b, &flat); err == nil && flat.MasterVolume != nil {
		return *flat.MasterVolume
	}
	return 1
}

func getEyeColorSetting() (eyeColorSettingResponse, error) {
	var resp eyeColorSettingResponse
	doc, err := pullRobotSettings()
	if err != nil {
		return resp, err
	}
	resp.Preset = doc.EyeColor
	if doc.CustomEyeColor.Enabled {
		resp.IsCustom = true
		resp.CustomHue = float32(doc.CustomEyeColor.Hue)
		resp.CustomSaturation = float32(doc.CustomEyeColor.Saturation)
	}
	return resp, nil
}

func setPresetEyeColor(preset string) error {
	url := "https://localhost:443/v1/update_settings"
	body := []byte(fmt.Sprintf(
		`{"update_settings":true,"settings":{"custom_eye_color":{"enabled":false,"hue":0,"saturation":0},"eye_color":%s}}`,
		preset,
	))
	req, err := http.NewRequest("POST", url, bytes.NewBuffer(body))
	if err != nil {
		return err
	}
	guid, err := vars.GetGUID()
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+guid)
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Transport: transCfg}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return nil
}

func setCustomEyeColor(hue, sat string) error {
	url := "https://localhost:443/v1/update_settings"
	body := []byte(fmt.Sprintf(
		`{"update_settings":true,"settings":{"custom_eye_color":{"enabled":true,"hue":%s,"saturation":%s}}}`,
		hue, sat,
	))
	req, err := http.NewRequest("POST", url, bytes.NewBuffer(body))
	if err != nil {
		return err
	}
	guid, err := vars.GetGUID()
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+guid)
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Transport: transCfg}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return nil
}

func pullRobotSettings() (robotSettingsJson, error) {
	v, err := vars.GetVec()
	if err != nil {
		return robotSettingsJson{}, err
	}
	r, err := v.Conn.PullJdocs(ctx,
		&vectorpb.PullJdocsRequest{
			JdocTypes: []vectorpb.JdocType{
				vectorpb.JdocType_ROBOT_SETTINGS,
			},
		},
	)
	if err != nil {
		return robotSettingsJson{}, err
	}
	if len(r.NamedJdocs) == 0 {
		return robotSettingsJson{}, errors.New("empty jdocs")
	}
	var decodedDoc robotSettingsJson
	if err := json.Unmarshal([]byte(r.NamedJdocs[0].Doc.JsonDoc), &decodedDoc); err != nil {
		return robotSettingsJson{}, err
	}
	return decodedDoc, nil
}

func locationFromDisk() (string, error) {
	data, err := os.ReadFile("/data/data/com.anki.victor/persistent/jdocs/vic.RobotSettings.json")
	if err != nil {
		return "", err
	}
	var wrapped struct {
		Jdoc robotSettingsJson `json:"jdoc"`
	}
	if err := json.Unmarshal(data, &wrapped); err != nil {
		return "", err
	}
	if strings.TrimSpace(wrapped.Jdoc.DefaultLocation) != "" {
		return wrapped.Jdoc.DefaultLocation, nil
	}
	var direct robotSettingsJson
	if err := json.Unmarshal(data, &direct); err != nil {
		return "", err
	}
	return direct.DefaultLocation, nil
}

func getLocation() (string, error) {
	v, err := vars.GetVec()
	if err != nil {
		if loc, diskErr := locationFromDisk(); diskErr == nil && strings.TrimSpace(loc) != "" {
			return loc, nil
		}
		return "", err
	}
	r, err := v.Conn.PullJdocs(ctx,
		&vectorpb.PullJdocsRequest{
			JdocTypes: []vectorpb.JdocType{
				vectorpb.JdocType_ROBOT_SETTINGS,
			},
		},
	)
	if err != nil {
		if loc, diskErr := locationFromDisk(); diskErr == nil {
			return loc, nil
		}
		return "", err
	}
	if len(r.NamedJdocs) == 0 {
		if loc, diskErr := locationFromDisk(); diskErr == nil {
			return loc, nil
		}
		return "", errors.New("empty jdocs")
	}
	doc := r.NamedJdocs[0].Doc.JsonDoc
	var decodedDoc robotSettingsJson
	json.Unmarshal([]byte(doc), &decodedDoc)
	if strings.TrimSpace(decodedDoc.DefaultLocation) == "" {
		if loc, diskErr := locationFromDisk(); diskErr == nil && strings.TrimSpace(loc) != "" {
			return loc, nil
		}
	}
	return decodedDoc.DefaultLocation, nil
}

func timezoneFromDisk() (string, error) {
	data, err := os.ReadFile("/data/data/com.anki.victor/persistent/jdocs/vic.RobotSettings.json")
	if err != nil {
		return "", err
	}
	var wrapped struct {
		Jdoc robotSettingsJson `json:"jdoc"`
	}
	if err := json.Unmarshal(data, &wrapped); err != nil {
		return "", err
	}
	if strings.TrimSpace(wrapped.Jdoc.TimeZone) != "" {
		return wrapped.Jdoc.TimeZone, nil
	}
	var direct robotSettingsJson
	if err := json.Unmarshal(data, &direct); err != nil {
		return "", err
	}
	return direct.TimeZone, nil
}

func getTimezone() (string, error) {
	v, err := vars.GetVec()
	if err != nil {
		if tz, diskErr := timezoneFromDisk(); diskErr == nil && strings.TrimSpace(tz) != "" {
			return tz, nil
		}
		return "", err
	}
	r, err := v.Conn.PullJdocs(ctx,
		&vectorpb.PullJdocsRequest{
			JdocTypes: []vectorpb.JdocType{
				vectorpb.JdocType_ROBOT_SETTINGS,
			},
		},
	)
	if err != nil {
		if tz, diskErr := timezoneFromDisk(); diskErr == nil {
			return tz, nil
		}
		return "", err
	}
	if len(r.NamedJdocs) == 0 {
		if tz, diskErr := timezoneFromDisk(); diskErr == nil {
			return tz, nil
		}
		return "", errors.New("empty jdocs")
	}
	doc := r.NamedJdocs[0].Doc.JsonDoc
	var decodedDoc robotSettingsJson
	json.Unmarshal([]byte(doc), &decodedDoc)
	if strings.TrimSpace(decodedDoc.TimeZone) == "" {
		if tz, diskErr := timezoneFromDisk(); diskErr == nil && strings.TrimSpace(tz) != "" {
			return tz, nil
		}
	}
	return decodedDoc.TimeZone, nil
}

func getFahrenheit() (bool, error) {
	v, err := vars.GetVec()
	if err != nil {
		return false, err
	}
	r, err := v.Conn.PullJdocs(ctx,
		&vectorpb.PullJdocsRequest{
			JdocTypes: []vectorpb.JdocType{
				vectorpb.JdocType_ROBOT_SETTINGS,
			},
		},
	)
	if err != nil {
		return false, err
	}
	doc := r.NamedJdocs[0].Doc.JsonDoc
	var decodedDoc robotSettingsJson
	json.Unmarshal([]byte(doc), &decodedDoc)
	return decodedDoc.TempIsFahrenheit, nil
}

var transCfg = &http.Transport{
	TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, // ignore SSL warnings
}

func setSettingSDKstring(setting string, value string) error {
	url := "https://localhost:443/v1/update_settings"
	var updateJSON = []byte(`{"update_settings": true, "settings": {"` + setting + `": "` + value + `" } }`)
	req, _ := http.NewRequest("POST", url, bytes.NewBuffer(updateJSON))
	guid, err := vars.GetGUID()
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+guid)
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Transport: transCfg}
	_, err = client.Do(req)
	if err != nil {
		panic(err)
	}
	return nil
}

func setSettingSDKintbool(setting string, value string) error {
	url := "https://localhost:443/v1/update_settings"
	var updateJSON = []byte(`{"update_settings": true, "settings": {"` + setting + `": ` + value + ` } }`)
	req, _ := http.NewRequest("POST", url, bytes.NewBuffer(updateJSON))
	guid, err := vars.GetGUID()
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+guid)
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Transport: transCfg}
	resp, err := client.Do(req)
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()
	return nil
}

type robotSettingsJson struct {
	ButtonWakeword int  `json:"button_wakeword"`
	Clock24Hour    bool `json:"clock_24_hour"`
	CustomEyeColor struct {
		Enabled    bool    `json:"enabled"`
		Hue        float64 `json:"hue"`
		Saturation float64 `json:"saturation"`
	} `json:"custom_eye_color"`
	DefaultLocation  string `json:"default_location"`
	DistIsMetric     bool   `json:"dist_is_metric"`
	EyeColor         int    `json:"eye_color"`
	Locale           string `json:"locale"`
	MasterVolume     int    `json:"master_volume"`
	TempIsFahrenheit bool   `json:"temp_is_fahrenheit"`
	TimeZone         string `json:"time_zone"`
}
