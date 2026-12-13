package macos

import (
	"strings"
	"testing"
	"time"
	"unsafe"
)

func TestFocusedAttributeReads(t *testing.T) {
	for _, tt := range []struct {
		name, selected             string
		length                     int
		secure, missing, oversized bool
		wantRange, wantValue       int
	}{
		{name: "selected", selected: "text", length: 4},
		{name: "secure", selected: "secret", secure: true},
		{name: "no selection", wantRange: 1, wantValue: 1},
		{name: "whitespace range", selected: " ", length: 1, wantRange: 1},
		{name: "unknown range", length: -1, wantRange: 1},
		{name: "no selection attribute", missing: true, wantRange: 1},
		{name: "oversized document", oversized: true, wantRange: 1, wantValue: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			attrs := map[string]string{"AXRole": "AXTextArea", "AXValue": "line"}
			if !tt.missing {
				attrs["AXSelectedText"] = tt.selected
			}
			if tt.secure {
				attrs["AXSubrole"] = "AXSecureTextField"
			}
			if tt.oversized {
				attrs["AXValue"] = strings.Repeat("文", maxComparedValue/3+1)
			}
			calls := stubFocused(t, attrs, tt.length)
			f, err := FocusedElement(150 * time.Millisecond)
			if err != nil {
				t.Fatal(err)
			}
			if f.Secure() != tt.secure || tt.secure && calls["AXSelectedText"] != 0 {
				t.Fatal("password field protection failed")
			}
			if calls["AXSelectedTextRange"] != tt.wantRange || calls["AXValue"] != tt.wantValue {
				t.Fatalf("attribute calls: %v", calls)
			}
			if !tt.secure && (f.Selected != tt.selected || f.HasSelection == tt.missing) {
				t.Fatal("unexpected selected text")
			}
			if tt.wantRange == 0 && f.SelectedLength != -1 {
				t.Fatal("unread range must be unknown")
			}
			if (f.Value == "line") != (tt.wantValue == 1 && !tt.oversized) || tt.oversized && f.Value != "" {
				t.Fatal("unexpected comparison text")
			}
		})
	}
}

func TestKeyCodeTracksInputSource(t *testing.T) {
	if err := openFrameworks(); err != nil {
		t.Fatal(err)
	}
	if tisInputSourceID == 0 || tisUnicodeKeyLayoutData == 0 {
		t.Fatal("missing input source property")
	}
	source, property, translate, cache := tisCopyCurrentKeyboardLayoutInputSource, tisGetInputSourceProperty, ucKeyTranslate, keyCodes
	defer func() {
		tisCopyCurrentKeyboardLayoutInputSource, tisGetInputSourceProperty, ucKeyTranslate, keyCodes = source, property, translate, cache
	}()
	withPool(func() {
		id, c, calls := "test.first", uint16(2), 0
		data := nsData([]byte{0})
		tisCopyCurrentKeyboardLayoutInputSource = func() uintptr { return uintptr(send(nsString(id), "retain")) }
		tisGetInputSourceProperty = func(src, key uintptr) uintptr {
			if key == tisInputSourceID {
				return src
			}
			return uintptr(data)
		}
		ucKeyTranslate = func(_ unsafe.Pointer, key, _ uint16, _, _, _ uint32, _ *uint32, _ int, n *int, ch *uint16) int32 {
			calls++
			if key == c {
				*n, *ch = 1, 'c'
			}
			return 0
		}
		if KeyCodeFor('c') != c || calls == 0 {
			t.Fatal("first lookup did not translate")
		}
		calls = 0
		if KeyCodeFor('c') != c || calls != 0 {
			t.Fatal("unchanged source repeated translation")
		}
		if KeyCodeFor('x') != ansiC || calls != 128 {
			t.Fatal("missing key did not fall back")
		}
		calls = 0
		if KeyCodeFor('x') != ansiC || calls != 0 {
			t.Fatal("repeated an unsuccessful search")
		}
		id, c = "test.second", 5
		if KeyCodeFor('c') != c || calls == 0 {
			t.Fatal("source change did not invalidate cached codes")
		}
	})
}

func TestReadOnlyKeyTap(t *testing.T) {
	enable, flags := cgEventTapEnable, cgEventGetFlags
	var got KeyEvent
	old := activeTap.Swap(&keyTap{port: 7, fn: func(ev KeyEvent) { got = ev }})
	defer func() {
		activeTap.Store(old)
		cgEventTapEnable, cgEventGetFlags = enable, flags
	}()
	restarts := 0
	cgEventTapEnable = func(port uintptr, enabled bool) {
		if port != 7 || !enabled {
			t.Fatal("did not re-enable the active tap")
		}
		restarts++
	}
	cgEventGetFlags = func(uintptr) uint64 { return 42 }
	for _, typ := range []uint32{eventFlagsChanged, eventKeyDown, eventTapDisabledByTO, eventTapDisabledByUsr} {
		if onTapEvent(0, typ, 3, 0) != 3 {
			t.Fatal("event changed")
		}
		if typ == eventFlagsChanged && got != (KeyEvent{Flags: 42}) {
			t.Fatal("modifier event lost")
		}
	}
	if restarts != 2 || got != (KeyEvent{Flags: 42, KeyDown: true}) {
		t.Fatalf("restarts: %d, last key: %+v", restarts, got)
	}
	if n := testing.AllocsPerRun(100, func() { onTapEvent(0, eventKeyDown, 3, 0) }); n != 0 {
		t.Fatalf("key dispatch allocations: %v", n)
	}
}
