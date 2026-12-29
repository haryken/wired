package mods

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"time"
)

const (
	btSocketPath = "/data/misc/bluetooth/abtd.socket"

	btMsgStartClassicScan   = 23
	btMsgStopClassicScan    = 24
	btMsgClassicConnect     = 25
	btMsgClassicDisconnect  = 26
	btMsgClassicForget      = 27
	btMsgGetClassicStatus   = 28
	btMsgOnClassicScan      = 29
	btMsgOnClassicStatus    = 30

	btHeaderSize     = 16
	btMaxPayload     = 4096 - 12
	btAddressSize    = 18
	btClassicName    = 64
	btClassicError   = 96
	btDeviceRecord   = 98
	btStatusPayload  = 190
)

type btFoundDevice struct {
	Addr      string `json:"addr"`
	Name      string `json:"name"`
	RSSI      int    `json:"rssi"`
	COD       int    `json:"cod"`
	Bonded    bool   `json:"bonded"`
	Connected bool   `json:"connected"`
}

type btDaemonStatus struct {
	Scanning  bool
	Bonding   bool
	Connected bool
	Address   string
	Name      string
	Error     string
	Found     []btFoundDevice
}

type btIPC struct {
	mu         sync.Mutex
	conn       net.Conn
	status     btDaemonStatus
	statusSeen bool
}

func newBTIPC() *btIPC {
	return &btIPC{}
}

func (c *btIPC) closeLocked() {
	if c.conn != nil {
		_ = c.conn.Close()
		c.conn = nil
	}
}

func (c *btIPC) ensureLocked() error {
	if c.conn != nil {
		return nil
	}
	conn, err := net.DialTimeout("unix", btSocketPath, 2*time.Second)
	if err != nil {
		return err
	}
	c.conn = conn
	go c.readLoop(conn)
	return nil
}

func btPack(msgType uint32, payload []byte) []byte {
	buf := make([]byte, btHeaderSize+len(payload))
	copy(buf[0:4], []byte{'i', 'p', 'c', 'f'})
	binary.LittleEndian.PutUint32(buf[4:8], 1)
	binary.LittleEndian.PutUint32(buf[8:12], msgType)
	binary.LittleEndian.PutUint32(buf[12:16], uint32(len(payload)))
	copy(buf[16:], payload)
	return buf
}

func btCString(b []byte) string {
	n := 0
	for n < len(b) && b[n] != 0 {
		n++
	}
	return strings.TrimSpace(string(b[:n]))
}

func (c *btIPC) sendLocked(msgType uint32, payload []byte) error {
	if err := c.ensureLocked(); err != nil {
		return err
	}
	_ = c.conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	_, err := c.conn.Write(btPack(msgType, payload))
	if err != nil {
		c.closeLocked()
	}
	return err
}

func btAddrPayload(addr string) []byte {
	buf := make([]byte, btAddressSize)
	copy(buf, []byte(strings.ToLower(strings.TrimSpace(addr))))
	return buf
}

func (c *btIPC) request(msgType uint32, payload []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sendLocked(msgType, payload)
}

func (c *btIPC) snapshot() btDaemonStatus {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := c.status
	out.Found = append([]btFoundDevice(nil), c.status.Found...)
	return out
}

func (c *btIPC) readLoop(conn net.Conn) {
	defer func() {
		c.mu.Lock()
		if c.conn == conn {
			c.closeLocked()
		}
		c.mu.Unlock()
	}()
	hdr := make([]byte, btHeaderSize)
	for {
		if _, err := io.ReadFull(conn, hdr); err != nil {
			return
		}
		if string(hdr[0:4]) != "ipcf" || binary.LittleEndian.Uint32(hdr[4:8]) != 1 {
			return
		}
		msgType := binary.LittleEndian.Uint32(hdr[8:12])
		length := binary.LittleEndian.Uint32(hdr[12:16])
		if length > btMaxPayload {
			return
		}
		payload := make([]byte, length)
		if length > 0 {
			if _, err := io.ReadFull(conn, payload); err != nil {
				return
			}
		}
		c.handle(msgType, payload)
	}
}

func (c *btIPC) handle(msgType uint32, payload []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch msgType {
	case btMsgOnClassicScan:
		if len(payload) < 8 {
			return
		}
		scanning := binary.LittleEndian.Uint32(payload[0:4]) != 0
		count := int(binary.LittleEndian.Uint32(payload[4:8]))
		if count < 0 || 8+count*btDeviceRecord > len(payload) {
			return
		}
		found := make([]btFoundDevice, 0, count)
		for i := 0; i < count; i++ {
			off := 8 + i*btDeviceRecord
			rec := payload[off : off+btDeviceRecord]
			found = append(found, btFoundDevice{
				Addr:      btCString(rec[0:18]),
				Name:      btCString(rec[18:82]),
				RSSI:      int(int32(binary.LittleEndian.Uint32(rec[82:86]))),
				COD:       int(int32(binary.LittleEndian.Uint32(rec[86:90]))),
				Bonded:    binary.LittleEndian.Uint32(rec[90:94]) != 0,
				Connected: binary.LittleEndian.Uint32(rec[94:98]) != 0,
			})
		}
		c.status.Scanning = scanning
		c.status.Found = found
	case btMsgOnClassicStatus:
		if len(payload) < btStatusPayload {
			return
		}
		c.status.Scanning = binary.LittleEndian.Uint32(payload[0:4]) != 0
		c.status.Bonding = binary.LittleEndian.Uint32(payload[4:8]) != 0
		c.status.Connected = binary.LittleEndian.Uint32(payload[8:12]) != 0
		c.status.Address = btCString(payload[12:30])
		c.status.Name = btCString(payload[30:94])
		c.status.Error = btCString(payload[94:190])
		c.statusSeen = true
	}
}

func (c *btIPC) refresh() error {
	c.mu.Lock()
	c.statusSeen = false
	c.mu.Unlock()
	if err := c.request(btMsgGetClassicStatus, nil); err != nil {
		return err
	}
	deadline := time.Now().Add(400 * time.Millisecond)
	for time.Now().Before(deadline) {
		c.mu.Lock()
		seen := c.statusSeen
		c.mu.Unlock()
		if seen {
			return nil
		}
		time.Sleep(40 * time.Millisecond)
	}
	return fmt.Errorf("bluetooth daemon khong tra trang thai loa")
}

func (c *btIPC) available() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.ensureLocked(); err != nil {
		return fmt.Errorf("bluetooth daemon: %w", err)
	}
	if !c.statusSeen {
		return fmt.Errorf("bluetooth daemon thieu lenh loa")
	}
	return nil
}
