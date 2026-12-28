package mods

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/os-vector/wired/vars"
)

const quickIntentSock = "/run/vic-cloud/quick-intent.sock"

// QuickAction lets the :8080 page fire one voice intent per button.
type QuickAction struct {
	vars.Modification
}

func NewQuickAction() *QuickAction {
	return &QuickAction{}
}

func (m *QuickAction) Name() string { return "QuickAction" }

func (m *QuickAction) Description() string {
	return "Run one robot voice intent from the quick-action tab"
}

func (m *QuickAction) Load() error { return nil }

func (m *QuickAction) HTTP(w http.ResponseWriter, r *http.Request) {
	if !vars.IsEndpoint(r, "run") {
		vars.HTTPError(w, r, "unknown endpoint")
		return
	}
	id := strings.TrimSpace(r.FormValue("id"))
	if id == "" {
		vars.HTTPError(w, r, "missing id")
		return
	}
	resp, err := runQuickIntent(id)
	if err != nil {
		vars.HTTPError(w, r, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(resp)
}

func runQuickIntent(id string) ([]byte, error) {
	conn, err := net.DialTimeout("unix", quickIntentSock, 2*time.Second)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	body, err := json.Marshal(map[string]string{"id": id})
	if err != nil {
		return nil, err
	}
	if _, err := conn.Write(body); err != nil {
		return nil, err
	}
	if uc, ok := conn.(*net.UnixConn); ok {
		_ = uc.CloseWrite()
	}
	raw, err := io.ReadAll(io.LimitReader(conn, 1024))
	if err != nil {
		return nil, err
	}
	var parsed struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	if !parsed.OK {
		if parsed.Error == "" {
			parsed.Error = "intent was not accepted"
		}
		return nil, errString(parsed.Error)
	}
	return raw, nil
}

type errString string

func (e errString) Error() string { return string(e) }
