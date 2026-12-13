package macos

import (
	"image"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

func BenchmarkKeyCodeFor(b *testing.B) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := openFrameworks(); err != nil {
		b.Fatal(err)
	}
	withPool(func() {
		KeyCodeFor('c')
		b.ReportAllocs()
		for b.Loop() {
			KeyCodeFor('c')
		}
	})
}

func BenchmarkEventTapIdle(b *testing.B) {
	if err := load(); err != nil {
		b.Fatal(err)
	}
	if err := openFrameworks(); err != nil {
		b.Fatal(err)
	}
	// Read the flags of a local empty event. No tap is installed or event posted.
	var create func(uintptr) uintptr
	purego.RegisterLibFunc(&create, libCG, "CGEventCreate")
	event := create(0)
	if event == 0 {
		b.Fatal("no local event")
	}
	defer cfRelease(event)
	old := activeTap.Swap(&keyTap{port: 1, fn: func(KeyEvent) {}})
	defer activeTap.Store(old)
	b.ReportAllocs()
	for b.Loop() {
		onTapEvent(0, eventKeyDown, event, 0)
	}
}

func BenchmarkEventTapInactive(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		onTapEvent(0, eventKeyDown, 0, 0)
	}
}

// stubFocused keeps the real attribute decoding and ownership rules but never
// contacts another app. A negative length means the range is unavailable.
func stubFocused(t testing.TB, attributes map[string]string, length int) map[string]int {
	t.Helper()
	if err := openFrameworks(); err != nil {
		t.Fatal(err)
	}
	trusted, create, timeout, read := axIsProcessTrusted, axCreateSystemWide, axSetMessagingTimeout, axCopyAttributeValue
	values := make(map[string]objc.ID)
	withPool(func() {
		values["AXFocusedUIElement"] = send(nsString("field"), "retain")
		for name, value := range attributes {
			values[name] = send(nsString(value), "retain")
		}
		if length >= 0 {
			var makeValue func(int32, unsafe.Pointer) objc.ID
			purego.RegisterLibFunc(&makeValue, libAS, "AXValueCreate")
			values["AXSelectedTextRange"] = makeValue(axValueCFRange, unsafe.Pointer(&[2]int{0, length}))
		}
	})
	t.Cleanup(func() {
		axIsProcessTrusted, axCreateSystemWide, axSetMessagingTimeout, axCopyAttributeValue = trusted, create, timeout, read
		for _, v := range values {
			cfRelease(uintptr(v))
		}
	})
	calls := make(map[string]int)
	axIsProcessTrusted = func() bool { return true }
	axCreateSystemWide = func() uintptr { return uintptr(send(values["AXFocusedUIElement"], "retain")) }
	axSetMessagingTimeout = func(uintptr, float32) int32 { return axErrorSuccess }
	axCopyAttributeValue = func(_ uintptr, key uintptr, out *uintptr) int32 {
		name := goString(objc.ID(key))
		calls[name]++
		if v := values[name]; v != 0 {
			*out = uintptr(send(v, "retain"))
			return axErrorSuccess
		}
		return -1
	}
	return calls
}

func BenchmarkAXFastPath(b *testing.B) {
	stubFocused(b, map[string]string{
		"AXRole": "AXTextArea", "AXSelectedText": "selected", "AXValue": strings.Repeat("x", 64<<10),
	}, 8)
	b.ReportAllocs()
	for b.Loop() {
		f, err := FocusedElement(150 * time.Millisecond)
		if err != nil || f.Selected != "selected" {
			b.Fatalf("selection: %q, %v", f.Selected, err)
		}
	}
}

func BenchmarkCaptureRGBA(b *testing.B) {
	src := image.NewRGBA(image.Rect(0, 0, 1920, 1080))
	for i := range src.Pix {
		src.Pix[i] = byte(i)
	}
	img, err := ImageFromRGBA(src)
	if err != nil {
		b.Fatal(err)
	}
	defer img.Release()
	b.SetBytes(int64(len(src.Pix)))
	b.ReportAllocs()
	for b.Loop() {
		img.RGBA()
	}
}

func BenchmarkWarmUpImage(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		img := warmUpImage()
		if img == nil {
			b.Fatal("no warm-up image")
		}
		img.Release()
	}
}

// Build an offscreen menu with five symbols, a badge and three status items.
func BenchmarkMenuObserver(b *testing.B) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for _, title := range []string{"copy", "check", "restart", "show", "hide"} {
		stop, err := InstallMenuItemSymbol(title, "circle")
		if err != nil {
			b.Fatal(err)
		}
		defer stop()
	}
	stop, err := InstallMenuItemBadge("check", "0.1.2")
	if err != nil {
		b.Fatal(err)
	}
	defer stop()
	for _, title := range []string{"status", "config", "update"} {
		s, err := WatchStatusMenuItem(title)
		if err != nil {
			b.Fatal(err)
		}
		defer s.Close()
	}
	b.ReportAllocs()
	for b.Loop() {
		withPool(func() {
			menu := send(send(class("NSMenu"), "alloc"), "initWithTitle:", nsString("Kami"))
			defer send(menu, "release")
			for _, label := range []string{"status", "config", "update", "", "panel", "capture", "", "show", "copy", "check", "restart", "quit"} {
				send(menu, "addItemWithTitle:action:keyEquivalent:", nsString(label), 0, nsString(""))
			}
		})
	}
}
