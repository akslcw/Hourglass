// Package wlidle implements a minimal pure-Go Wayland client for ext-idle-notify-v1.
package wlidle

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"time"
)

// DefaultTimeout is the default idle threshold (5 minutes).
const DefaultTimeout = 5 * time.Minute

// Standard Wayland object IDs and opcodes used by this client.
const (
	ObjDisplay  uint32 = 1
	ObjRegistry uint32 = 2
	ObjSyncCB   uint32 = 3
	ObjSeat     uint32 = 4
	ObjNotifier uint32 = 5
	ObjNotif    uint32 = 6

	// wl_display requests
	OpDisplaySync        uint16 = 0
	OpDisplayGetRegistry uint16 = 1

	// wl_display events
	EvDisplayError    uint16 = 0
	EvDisplayDeleteID uint16 = 1

	// wl_registry requests & events
	OpRegistryBind   uint16 = 0
	EvRegistryGlobal uint16 = 0

	// wl_callback events
	EvCallbackDone uint16 = 0

	// ext_idle_notifier_v1 requests (request 0 is destroy)
	OpNotifierGetIdleNotification uint16 = 1

	// ext_idle_notification_v1 events
	EvNotifIdled   uint16 = 0
	EvNotifResumed uint16 = 1
)

var wireOrder = binary.NativeEndian

// Message is a single Wayland wire protocol frame.
type Message struct {
	ObjectID uint32
	Opcode   uint16
	Payload  []byte
}

// EncodeMessage encodes a Wayland wire message header + 4-byte-aligned payload.
func EncodeMessage(objID uint32, opcode uint16, payload []byte) []byte {
	size := 8 + len(payload)
	out := make([]byte, size)
	wireOrder.PutUint32(out[0:4], objID)
	wireOrder.PutUint32(out[4:8], uint32(size)<<16|uint32(opcode))
	copy(out[8:], payload)
	return out
}

// ReadMessage reads a single Wayland wire message from r.
func ReadMessage(r io.Reader) (Message, error) {
	var hdr [8]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return Message{}, err
	}
	objID := wireOrder.Uint32(hdr[0:4])
	sizeOp := wireOrder.Uint32(hdr[4:8])
	size := int(sizeOp >> 16)
	opcode := uint16(sizeOp & 0xffff)
	if size < 8 || size%4 != 0 || size > 65536 {
		return Message{}, fmt.Errorf("invalid wayland message size %d", size)
	}
	payload := make([]byte, size-8)
	if len(payload) > 0 {
		if _, err := io.ReadFull(r, payload); err != nil {
			return Message{}, err
		}
	}
	return Message{ObjectID: objID, Opcode: opcode, Payload: payload}, nil
}

// PutUint32 appends a uint32 in native byte order.
func PutUint32(b *bytes.Buffer, v uint32) {
	var tmp [4]byte
	wireOrder.PutUint32(tmp[:], v)
	b.Write(tmp[:])
}

// PutString appends a Wayland NUL-terminated string padded to a 4-byte boundary.
func PutString(b *bytes.Buffer, s string) {
	n := uint32(len(s) + 1)
	PutUint32(b, n)
	b.WriteString(s)
	b.WriteByte(0)
	if rem := int(n) % 4; rem != 0 {
		var pad [3]byte
		b.Write(pad[:4-rem])
	}
}

// ReadUint32 reads one uint32 from payload and returns the remaining slice.
func ReadUint32(b []byte) (uint32, []byte, error) {
	if len(b) < 4 {
		return 0, nil, errors.New("short wayland uint32")
	}
	return wireOrder.Uint32(b[:4]), b[4:], nil
}

// ReadString reads a Wayland string from payload and returns the remaining slice.
func ReadString(b []byte) (string, []byte, error) {
	n, rest, err := ReadUint32(b)
	if err != nil {
		return "", nil, err
	}
	if n == 0 {
		return "", rest, nil
	}
	padded := int((n + 3) &^ 3)
	if len(rest) < padded {
		return "", nil, errors.New("short wayland string")
	}
	raw := rest[:n]
	if raw[n-1] == 0 {
		raw = raw[:n-1]
	}
	return string(raw), rest[padded:], nil
}

// EncodeSync encodes wl_display.sync(callbackID).
func EncodeSync(callbackID uint32) []byte {
	var buf bytes.Buffer
	PutUint32(&buf, callbackID)
	return EncodeMessage(ObjDisplay, OpDisplaySync, buf.Bytes())
}

// EncodeGetRegistry encodes wl_display.get_registry(registryID).
func EncodeGetRegistry(registryID uint32) []byte {
	var buf bytes.Buffer
	PutUint32(&buf, registryID)
	return EncodeMessage(ObjDisplay, OpDisplayGetRegistry, buf.Bytes())
}

// EncodeRegistryBind encodes wl_registry.bind(name, interface, version, newID).
func EncodeRegistryBind(registryID, name uint32, iface string, version, newID uint32) []byte {
	var buf bytes.Buffer
	PutUint32(&buf, name)
	PutString(&buf, iface)
	PutUint32(&buf, version)
	PutUint32(&buf, newID)
	return EncodeMessage(registryID, OpRegistryBind, buf.Bytes())
}

// EncodeGetIdleNotification encodes ext_idle_notifier_v1.get_idle_notification(id, timeout, seat).
func EncodeGetIdleNotification(notifierID, notifID, timeoutMs, seatID uint32) []byte {
	var buf bytes.Buffer
	PutUint32(&buf, notifID)
	PutUint32(&buf, timeoutMs)
	PutUint32(&buf, seatID)
	return EncodeMessage(notifierID, OpNotifierGetIdleNotification, buf.Bytes())
}

// DecodeDisplayError decodes wl_display.error(object_id, code, message).
func DecodeDisplayError(payload []byte) (objID, code uint32, msg string, err error) {
	objID, rest, err := ReadUint32(payload)
	if err != nil {
		return 0, 0, "", err
	}
	code, rest, err = ReadUint32(rest)
	if err != nil {
		return 0, 0, "", err
	}
	msg, _, err = ReadString(rest)
	return objID, code, msg, err
}

// DecodeDisplayDeleteID decodes wl_display.delete_id(id).
func DecodeDisplayDeleteID(payload []byte) (uint32, error) {
	id, _, err := ReadUint32(payload)
	return id, err
}

// DecodeRegistryGlobal decodes wl_registry.global(name, interface, version).
func DecodeRegistryGlobal(payload []byte) (name uint32, iface string, version uint32, err error) {
	name, rest, err := ReadUint32(payload)
	if err != nil {
		return 0, "", 0, err
	}
	iface, rest, err = ReadString(rest)
	if err != nil {
		return 0, "", 0, err
	}
	version, _, err = ReadUint32(rest)
	return name, iface, version, err
}

// DecodeCallbackDone decodes wl_callback.done(callback_data).
func DecodeCallbackDone(payload []byte) (uint32, error) {
	data, _, err := ReadUint32(payload)
	return data, err
}
