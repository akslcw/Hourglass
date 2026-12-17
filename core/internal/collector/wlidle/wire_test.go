package wlidle

import (
	"bytes"
	"testing"
)

func TestWireCodecRoundTrip(t *testing.T) {
	// 1. wl_display.get_registry(2) + sync(3)
	stream := append(EncodeGetRegistry(ObjRegistry), EncodeSync(ObjSyncCB)...)
	r := bytes.NewReader(stream)

	m1, err := ReadMessage(r)
	if err != nil {
		t.Fatal(err)
	}
	if m1.ObjectID != ObjDisplay || m1.Opcode != OpDisplayGetRegistry {
		t.Fatalf("unexpected m1 header: %+v", m1)
	}
	regID, _, err := ReadUint32(m1.Payload)
	if err != nil || regID != ObjRegistry {
		t.Fatalf("regID = %d, err = %v", regID, err)
	}

	m2, err := ReadMessage(r)
	if err != nil {
		t.Fatal(err)
	}
	if m2.ObjectID != ObjDisplay || m2.Opcode != OpDisplaySync {
		t.Fatalf("unexpected m2 header: %+v", m2)
	}

	// 2. wl_registry.bind with string padding (various lengths)
	for _, iface := range []string{"wl_seat", "ext_idle_notifier_v1", "a", "ab", "abc", "abcd"} {
		raw := EncodeRegistryBind(ObjRegistry, 42, iface, 1, ObjNotifier)
		if len(raw)%4 != 0 {
			t.Fatalf("bind frame for %q not 4-byte aligned: %d", iface, len(raw))
		}
		msg, err := ReadMessage(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("ReadMessage(%q): %v", iface, err)
		}
		if msg.ObjectID != ObjRegistry || msg.Opcode != OpRegistryBind {
			t.Fatalf("unexpected bind header: %+v", msg)
		}
		name, rest, err := ReadUint32(msg.Payload)
		if err != nil || name != 42 {
			t.Fatalf("name = %d, err = %v", name, err)
		}
		gotIface, rest, err := ReadString(rest)
		if err != nil || gotIface != iface {
			t.Fatalf("iface = %q, want %q (err=%v)", gotIface, iface, err)
		}
		ver, rest, err := ReadUint32(rest)
		if err != nil || ver != 1 {
			t.Fatalf("ver = %d, err = %v", ver, err)
		}
		newID, rest, err := ReadUint32(rest)
		if err != nil || newID != ObjNotifier || len(rest) != 0 {
			t.Fatalf("newID = %d, rest = %d, err = %v", newID, len(rest), err)
		}
	}

	// 3. ext_idle_notifier_v1.get_idle_notification(6, 300000, 4)
	rawNotif := EncodeGetIdleNotification(ObjNotifier, ObjNotif, 300_000, ObjSeat)
	msg, err := ReadMessage(bytes.NewReader(rawNotif))
	if err != nil {
		t.Fatal(err)
	}
	if msg.ObjectID != ObjNotifier || msg.Opcode != OpNotifierGetIdleNotification {
		t.Fatalf("unexpected notifier header: %+v", msg)
	}
	id, rest, _ := ReadUint32(msg.Payload)
	timeout, rest, _ := ReadUint32(rest)
	seat, rest, _ := ReadUint32(rest)
	if id != ObjNotif || timeout != 300_000 || seat != ObjSeat || len(rest) != 0 {
		t.Fatalf("decoded args = (%d, %d, %d), rest=%d", id, timeout, seat, len(rest))
	}
}

func TestWireEventDecoders(t *testing.T) {
	// wl_registry.global
	var buf bytes.Buffer
	PutUint32(&buf, 7)
	PutString(&buf, "ext_idle_notifier_v1")
	PutUint32(&buf, 2)
	raw := EncodeMessage(ObjRegistry, EvRegistryGlobal, buf.Bytes())
	msg, err := ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	name, iface, ver, err := DecodeRegistryGlobal(msg.Payload)
	if err != nil || name != 7 || iface != "ext_idle_notifier_v1" || ver != 2 {
		t.Fatalf("DecodeRegistryGlobal = (%d, %q, %d, %v)", name, iface, ver, err)
	}

	// wl_display.error
	buf.Reset()
	PutUint32(&buf, 5)
	PutUint32(&buf, 1)
	PutString(&buf, "invalid object")
	raw = EncodeMessage(ObjDisplay, EvDisplayError, buf.Bytes())
	msg, err = ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	oid, code, text, err := DecodeDisplayError(msg.Payload)
	if err != nil || oid != 5 || code != 1 || text != "invalid object" {
		t.Fatalf("DecodeDisplayError = (%d, %d, %q, %v)", oid, code, text, err)
	}

	// wl_display.delete_id
	buf.Reset()
	PutUint32(&buf, 3)
	raw = EncodeMessage(ObjDisplay, EvDisplayDeleteID, buf.Bytes())
	msg, err = ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	delID, err := DecodeDisplayDeleteID(msg.Payload)
	if err != nil || delID != 3 {
		t.Fatalf("DecodeDisplayDeleteID = (%d, %v)", delID, err)
	}

	// ext_idle_notification_v1.idled / resumed (zero-length payload)
	for _, op := range []uint16{EvNotifIdled, EvNotifResumed} {
		raw := EncodeMessage(ObjNotif, op, nil)
		msg, err := ReadMessage(bytes.NewReader(raw))
		if err != nil || msg.ObjectID != ObjNotif || msg.Opcode != op || len(msg.Payload) != 0 {
			t.Fatalf("idle event op %d failed: %+v, %v", op, msg, err)
		}
	}

	// Invalid size rejected
	bad := []byte{1, 0, 0, 0, 0, 0, 5, 0} // size=5 (invalid)
	if _, err := ReadMessage(bytes.NewReader(bad)); err == nil {
		t.Fatal("expected error for invalid frame size")
	}
}
