package mods

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

const (
	wiredListenFlag = "/run/wired/listen_mic"
	wiredMicSock    = "/run/wired/mic.sock"
)

var (
	robotMicStreaming int32
	robotMicCancel    context.CancelFunc
	robotMicChannel   int32 = -1 // -1 = processed mono; 0..3 = raw channel
)

func stopRobotMicStream() {
	ctrlMu.Lock()
	c := robotMicCancel
	robotMicCancel = nil
	ctrlMu.Unlock()
	if c != nil {
		c()
	}
	_ = os.Remove(wiredListenFlag)
	atomic.StoreInt32(&robotMicStreaming, 0)
	atomic.StoreInt32(&robotMicChannel, -1)
}

func parseRobotMicChannel(r *http.Request) (int, error) {
	raw := r.URL.Query().Get("ch")
	if raw == "" {
		raw = r.FormValue("ch")
	}
	if raw == "" || raw == "mono" {
		return -1, nil
	}
	ch, err := strconv.Atoi(raw)
	if err != nil || ch < 0 || ch > 3 {
		return -1, fmt.Errorf("ch must be 0..3 or mono")
	}
	return ch, nil
}

func writeListenMicFlag(ch int) error {
	if err := os.MkdirAll("/run/wired", 0o755); err != nil {
		return err
	}
	body := "mono\n"
	if ch >= 0 && ch <= 3 {
		body = fmt.Sprintf("%d\n", ch)
	}
	return os.WriteFile(wiredListenFlag, []byte(body), 0o644)
}

const wiredMicRmsPath = "/run/wired/mic_ch_rms"

// serveMicTestLevels returns live per-channel mean-square levels from vic-anim
// while a mic test / listen stream is active.
func serveMicTestLevels(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	b, err := os.ReadFile(wiredMicRmsPath)
	if err != nil {
		fmt.Fprintf(w, `{"ok":false,"streaming":%v,"ch":%d}`,
			atomic.LoadInt32(&robotMicStreaming) == 1,
			atomic.LoadInt32(&robotMicChannel))
		return
	}
	// Parse: sel=N rms0=.. rms1=.. rms2=.. rms3=.. play=..
	var sel int
	var r0, r1, r2, r3, play uint64
	if _, err := fmt.Sscanf(string(b), "sel=%d rms0=%d rms1=%d rms2=%d rms3=%d play=%d",
		&sel, &r0, &r1, &r2, &r3, &play); err != nil {
		fmt.Fprintf(w, `{"ok":false,"raw":%q}`, string(b))
		return
	}
	fmt.Fprintf(w,
		`{"ok":true,"sel":%d,"rms":[%d,%d,%d,%d],"play":%d,"streaming":%v,"ch":%d}`,
		sel, r0, r1, r2, r3, play,
		atomic.LoadInt32(&robotMicStreaming) == 1,
		atomic.LoadInt32(&robotMicChannel))
}

// serveRobotMicStream relays mic PCM from vic-anim (/run/wired/mic.sock,
// Int16 LE @ 16 kHz) to the browser WebSocket.
// Query ?ch=0..3 selects one raw mic; omit / mono = processed SE mix.
func serveRobotMicStream(w http.ResponseWriter, r *http.Request) {
	if atomic.LoadInt32(&bcAssuming) != 1 {
		http.Error(w, "assume control first", http.StatusForbidden)
		return
	}
	ch, err := parseRobotMicChannel(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if atomic.LoadInt32(&robotMicStreaming) == 1 {
		http.Error(w, "robot mic already streaming", http.StatusConflict)
		return
	}

	if err := os.MkdirAll("/run/wired", 0o755); err != nil {
		http.Error(w, "mkdir /run/wired: "+err.Error(), http.StatusInternalServerError)
		return
	}
	_ = os.Remove(wiredMicSock)
	pc, err := net.ListenPacket("unixgram", wiredMicSock)
	if err != nil {
		http.Error(w, "listen mic sock: "+err.Error(), http.StatusInternalServerError)
		return
	}
	_ = os.Chmod(wiredMicSock, 0o666)

	conn, err := micUpgrader.Upgrade(w, r, nil)
	if err != nil {
		_ = pc.Close()
		_ = os.Remove(wiredMicSock)
		log.Println("[Control] robot-mic ws upgrade:", err)
		return
	}

	if !atomic.CompareAndSwapInt32(&robotMicStreaming, 0, 1) {
		_ = conn.Close()
		_ = pc.Close()
		_ = os.Remove(wiredMicSock)
		return
	}
	atomic.StoreInt32(&robotMicChannel, int32(ch))

	ctx, cancel := context.WithCancel(context.Background())
	ctrlMu.Lock()
	if robotMicCancel != nil {
		robotMicCancel()
	}
	robotMicCancel = cancel
	ctrlMu.Unlock()

	if err := writeListenMicFlag(ch); err != nil {
		log.Println("[Control] listen_mic flag:", err)
	}

	defer func() {
		cancel()
		_ = os.Remove(wiredListenFlag)
		_ = pc.Close()
		_ = os.Remove(wiredMicSock)
		_ = conn.Close()
		atomic.StoreInt32(&robotMicStreaming, 0)
		atomic.StoreInt32(&robotMicChannel, -1)
		ctrlMu.Lock()
		if robotMicCancel != nil {
			robotMicCancel = nil
		}
		ctrlMu.Unlock()
	}()

	go func() {
		<-ctx.Done()
		_ = conn.Close()
		_ = pc.Close()
	}()
	go func() {
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				cancel()
				return
			}
		}
	}()

	mode := "mono"
	if ch >= 0 {
		mode = fmt.Sprintf("ch%d", ch)
	}
	_ = conn.WriteMessage(websocket.TextMessage,
		[]byte(fmt.Sprintf(`{"status":"ready","rate":16000,"mode":"%s","ch":%d}`, mode, ch)))

	buf := make([]byte, 4096)
	_ = pc.SetReadDeadline(time.Now().Add(15 * time.Second))
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		_ = pc.SetReadDeadline(time.Now().Add(3 * time.Second))
		n, _, err := pc.ReadFrom(buf)
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				if atomic.LoadInt32(&robotMicStreaming) == 1 {
					continue
				}
			}
			return
		}
		if n < 2 {
			continue
		}
		if n%2 != 0 {
			n--
		}
		chunk := make([]byte, n)
		copy(chunk, buf[:n])
		if err := conn.WriteMessage(websocket.BinaryMessage, chunk); err != nil {
			return
		}
	}
}
