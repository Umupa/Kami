package macos

import (
	"fmt"
	"slices"
	"sync"

	"github.com/ebitengine/purego/objc"
)

// InstallMenuItemSymbol gives newly created native menu items with title a
// template SF Symbol. Call before creating the tray, on the main thread; call
// the returned cleanup on the same thread when the app quits.
// MyGo does not expose menu item images or native menu handles.
func InstallMenuItemSymbol(title, symbol string) (func(), error) {
	if err := openFrameworks(); err != nil {
		return nil, err
	}
	var image objc.ID
	withPool(func() {
		image = send(class("NSImage"), "imageWithSystemSymbolName:accessibilityDescription:", nsString(symbol), 0)
		if image != 0 {
			send(image, "retain")
			send(image, "setTemplate:", true)
		}
	})
	if image == 0 {
		return nil, fmt.Errorf("menu symbol %q is unavailable", symbol)
	}
	stop := onMenuItemAdded(title, func(item objc.ID) { send(item, "setImage:", image) })
	return sync.OnceFunc(func() {
		stop()
		withPool(func() { send(image, "release") })
	}), nil
}

// InstallMenuItemBadge shows text at the trailing edge of newly created
// native menu items with title, in the secondary color, as a version
// beside its item. Same threading as InstallMenuItemSymbol.
func InstallMenuItemBadge(title, text string) (func(), error) {
	if err := openFrameworks(); err != nil {
		return nil, err
	}
	var badge objc.ID
	withPool(func() {
		badge = send(send(class("NSMenuItemBadge"), "alloc"), "initWithString:", nsString(text))
	})
	if badge == 0 {
		return nil, fmt.Errorf("menu badges are unavailable")
	}
	stop := onMenuItemAdded(title, func(item objc.ID) { send(item, "setBadge:", badge) })
	return sync.OnceFunc(func() {
		stop()
		withPool(func() { send(badge, "release") })
	}), nil
}

// AppKit posts synchronously on the menu's thread. Registrations, delivery
// and removal all run on the main thread. A title can have both icon and badge.
type menuHook struct{ apply func(objc.ID) }

var menuItems struct {
	observer objc.ID
	routes   map[string][]*menuHook
}

func menuItemAdded(_ objc.Block, notification objc.ID) {
	menu := send(notification, "object")
	index := send(send(notification, "userInfo"), "objectForKey:", nsString("NSMenuItemIndex"))
	if index == 0 {
		return
	}
	i := objc.Send[int](index, sel("integerValue"))
	if i < 0 || i >= objc.Send[int](menu, sel("numberOfItems")) {
		return
	}
	item := send(menu, "itemAtIndex:", i)
	for _, hook := range menuItems.routes[goString(send(item, "title"))] {
		hook.apply(item)
	}
}

func onMenuItemAdded(title string, apply func(item objc.ID)) func() {
	if menuItems.observer == 0 {
		menuItems.routes = make(map[string][]*menuHook)
		withPool(func() {
			block := objc.NewBlock(menuItemAdded)
			defer block.Release()
			center := send(class("NSNotificationCenter"), "defaultCenter")
			menuItems.observer = send(center, "addObserverForName:object:queue:usingBlock:",
				nsString("NSMenuDidAddItemNotification"), 0, 0, block)
			send(menuItems.observer, "retain")
		})
	}
	hook := &menuHook{apply}
	menuItems.routes[title] = append(menuItems.routes[title], hook)
	return func() {
		hooks := menuItems.routes[title]
		i := slices.Index(hooks, hook)
		if i < 0 {
			return
		}
		if len(hooks) > 1 {
			menuItems.routes[title] = slices.Delete(hooks, i, i+1)
			return
		}
		delete(menuItems.routes, title)
		if len(menuItems.routes) != 0 {
			return
		}
		withPool(func() {
			send(send(class("NSNotificationCenter"), "defaultCenter"), "removeObserver:", menuItems.observer)
			send(menuItems.observer, "release")
		})
		menuItems.observer, menuItems.routes = 0, nil
	}
}

// Tint is the color of a status symbol in a menu.
type Tint int

const (
	// TintNone draws the symbol as a template, in the menu's text color.
	TintNone Tint = iota
	TintGreen
	TintOrange
	TintRed
)

// StatusMenuItem is a native menu item whose SF Symbol changes after MyGo
// created it, as a status line does. It is found by the title it is created
// with; MyGo changes the title later, never the image.
type StatusMenuItem struct {
	item   objc.ID
	symbol string
	tint   Tint
	stop   func()
	images map[string]objc.ID
}

// WatchStatusMenuItem finds the native items created with title, the latest
// when the menu is rebuilt. Call before creating the tray, on the main
// thread; call Close on the same thread when the app quits.
func WatchStatusMenuItem(title string) (*StatusMenuItem, error) {
	if err := openFrameworks(); err != nil {
		return nil, err
	}
	s := &StatusMenuItem{images: map[string]objc.ID{}}
	s.stop = onMenuItemAdded(title, func(item objc.ID) {
		if item == s.item {
			return
		}
		send(item, "retain")
		if s.item != 0 {
			send(s.item, "release")
		}
		s.item = item
		s.apply()
	})
	return s, nil
}

// SetSymbol shows an SF Symbol in tint, now or once the item exists. Main
// thread only.
func (s *StatusMenuItem) SetSymbol(symbol string, tint Tint) {
	s.symbol, s.tint = symbol, tint
	withPool(s.apply)
}

func (s *StatusMenuItem) apply() {
	if s.item == 0 || s.symbol == "" {
		return
	}
	send(s.item, "setImage:", s.image())
}

// image is the symbol in its tint, made once per pair.
func (s *StatusMenuItem) image() objc.ID {
	key := fmt.Sprintf("%s/%d", s.symbol, s.tint)
	if img, ok := s.images[key]; ok {
		return img
	}
	img := send(class("NSImage"), "imageWithSystemSymbolName:accessibilityDescription:", nsString(s.symbol), 0)
	if img == 0 {
		return 0
	}
	if color := tintColor(s.tint); color != 0 {
		conf := send(class("NSImageSymbolConfiguration"), "configurationWithHierarchicalColor:", color)
		img = send(img, "imageWithSymbolConfiguration:", conf)
	} else {
		send(img, "setTemplate:", true)
	}
	send(img, "retain")
	s.images[key] = img
	return img
}

func tintColor(t Tint) objc.ID {
	switch t {
	case TintGreen:
		return send(class("NSColor"), "systemGreenColor")
	case TintOrange:
		return send(class("NSColor"), "systemOrangeColor")
	case TintRed:
		return send(class("NSColor"), "systemRedColor")
	}
	return 0
}

// Close stops watching and releases the item. Main thread only.
func (s *StatusMenuItem) Close() {
	if s.stop == nil {
		return
	}
	s.stop()
	s.stop = nil
	withPool(func() {
		if s.item != 0 {
			send(s.item, "release")
			s.item = 0
		}
		for _, img := range s.images {
			send(img, "release")
		}
		s.images = nil
	})
}
