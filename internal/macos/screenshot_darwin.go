package macos

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/ebitengine/purego/objc"
)

// Keep only SCDisplays, never the shareable content or its windows. The
// caller owns a separate retain while a screen change evicts the cache.
type displayCache struct {
	mu         sync.Mutex
	generation uint64
	byID       map[uint32]objc.ID
}

func (c *displayCache) invalidate() {
	c.mu.Lock()
	old := c.byID
	c.byID = nil
	c.generation++
	c.mu.Unlock()
	for _, display := range old {
		send(display, "release")
	}
}

func (c *displayCache) get(ctx context.Context, id uint32, find func(context.Context, uint32) (objc.ID, error)) (objc.ID, error) {
	c.mu.Lock()
	if d := c.byID[id]; d != 0 {
		display := send(d, "retain")
		c.mu.Unlock()
		return display, nil
	}
	generation := c.generation
	c.mu.Unlock()

	display, err := find(ctx, id)
	if err != nil {
		return 0, err
	}
	c.mu.Lock()
	// A notification may have arrived while ScreenCaptureKit was enumerating.
	if generation == c.generation && c.byID[id] == 0 {
		if c.byID == nil {
			c.byID = make(map[uint32]objc.ID)
		}
		c.byID[id] = send(display, "retain")
	}
	c.mu.Unlock()
	return display, nil
}

var displays displayCache

var watchDisplays = sync.OnceFunc(func() {
	withPool(func() {
		block := objc.NewBlock(func(objc.Block, objc.ID) { displays.invalidate() })
		defer block.Release()
		// The notification center owns this process-lifetime observer.
		send(send(class("NSNotificationCenter"), "defaultCenter"),
			"addObserverForName:object:queue:usingBlock:", nsString("NSApplicationDidChangeScreenParametersNotification"), 0, 0, block)
	})
})

// CaptureDisplay captures the full display at its native pixel size without
// the pointer. Display identity avoids AppKit/global-rectangle conversions.
func CaptureDisplay(ctx context.Context, displayID uint32, width, height int) (*Image, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if width <= 0 || height <= 0 {
		return nil, errors.New("macos: display has no pixels")
	}
	if err := loadScreenAccess(); err != nil {
		return nil, err
	}
	if !cgPreflightScreenCaptureAccess() {
		displays.invalidate()
		return nil, ErrNoScreenAccess
	}
	if err := loadImage(); err != nil {
		return nil, err
	}
	if err := loadScreenCaptureKit(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	watchDisplays()
	display, err := displays.get(ctx, displayID, findDisplay)
	if err != nil {
		displays.invalidate()
		return nil, err
	}
	defer send(display, "release")
	img, err := captureImage(ctx, display, width, height)
	if err != nil {
		displays.invalidate()
	}
	return img, err
}

func findDisplay(ctx context.Context, displayID uint32) (objc.ID, error) {
	type displayResult struct {
		display objc.ID
		err     error
	}
	d, err := awaitNative(ctx, func(deliver func(displayResult)) {
		block := objc.NewBlock(func(_ objc.Block, content, nserr objc.ID) {
			withPool(func() {
				var r displayResult
				if nserr != 0 {
					r.err = fmt.Errorf("macos: display enumeration failed: %s", goString(send(nserr, "localizedDescription")))
				} else {
					displays := send(content, "displays")
					for i := range objc.Send[int](displays, sel("count")) {
						d := send(displays, "objectAtIndex:", i)
						if objc.Send[uint32](d, sel("displayID")) == displayID {
							r.display = send(d, "retain")
							break
						}
					}
					if r.display == 0 {
						r.err = errors.New("macos: capture display is unavailable")
					}
				}
				deliver(r)
			})
		})
		defer block.Release()
		withPool(func() {
			send(class("SCShareableContent"), "getShareableContentExcludingDesktopWindows:onScreenWindowsOnly:completionHandler:", true, true, block)
		})
	}, func(r displayResult) {
		if r.display != 0 {
			send(r.display, "release")
		}
	})
	if err != nil {
		return 0, fmt.Errorf("macos: display enumeration: %w", err)
	}
	return d.display, d.err
}

func captureImage(ctx context.Context, display objc.ID, width, height int) (*Image, error) {
	type imageResult struct {
		image *Image
		err   error
	}
	r, err := awaitNative(ctx, func(deliver func(imageResult)) {
		block := objc.NewBlock(func(_ objc.Block, img uintptr, nserr objc.ID) {
			var r imageResult
			if img != 0 {
				r.image = &Image{ref: cgImageRetain(img), W: cgImageGetWidth(img), H: cgImageGetHeight(img)}
			}
			if nserr != 0 {
				r.err = fmt.Errorf("macos: capture failed: %s", goString(send(nserr, "localizedDescription")))
			}
			if r.image == nil && r.err == nil {
				r.err = errors.New("macos: capture returned no image")
			}
			deliver(r)
		})
		defer block.Release()
		withPool(func() {
			filter := send(send(send(class("SCContentFilter"), "alloc"), "initWithDisplay:excludingWindows:", display, send(class("NSArray"), "array")), "autorelease")
			config := send(send(send(class("SCStreamConfiguration"), "alloc"), "init"), "autorelease")
			if filter == 0 || config == 0 {
				deliver(imageResult{err: errors.New("macos: screen capture is unavailable")})
				return
			}
			send(config, "setWidth:", width)
			send(config, "setHeight:", height)
			send(config, "setShowsCursor:", false)
			send(config, "setCaptureResolution:", 1) // SCCaptureResolutionBest
			send(class("SCScreenshotManager"), "captureImageWithFilter:configuration:completionHandler:", filter, config, block)
		})
	}, func(r imageResult) { r.image.Release() })
	if err != nil {
		return nil, fmt.Errorf("macos: screen capture: %w", err)
	}
	if r.err != nil {
		r.image.Release()
		return nil, r.err
	}
	return r.image, nil
}

// ConfigureCaptureWindow makes a nonactivating MyGo panel a borderless
// window above everything, on every Space. It runs on the main thread before
// the window is shown.
func ConfigureCaptureWindow(handle uintptr) error {
	if handle == 0 {
		return errors.New("macos: capture window is unavailable")
	}
	if err := openFrameworks(); err != nil {
		return err
	}
	w := objc.ID(handle)
	// MyGo's Frameless keeps a titled, full-size-content window. A capture
	// must have no native titlebar or rounded frame over the frozen display.
	// The nonactivating bit was already present when MyGo created the panel.
	send(w, "setStyleMask:", 1<<7)                                 // borderless, NSWindowStyleMaskNonactivatingPanel
	send(w, "setLevel:", 1000)                                     // kCGScreenSaverWindowLevel
	send(w, "setCollectionBehavior:", (1<<0)|(1<<4)|(1<<6)|(1<<8)) // all Spaces, stationary, ignores cycle, full-screen auxiliary
	send(w, "setHidesOnDeactivate:", false)
	send(w, "setHasShadow:", false)
	send(w, "setOpaque:", true)
	send(w, "setAnimationBehavior:", 2) // NSWindowAnimationBehaviorNone
	return nil
}
