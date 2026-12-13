package macos

import (
	"context"
	"errors"
	"net"
	"net/url"
	"strconv"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var errProxy = errors.New("macos: system proxy unavailable")
var proxyAPI struct {
	settings                  func() objc.ID
	lookup                    func(objc.ID, objc.ID) objc.ID
	executeURL, executeScript func(objc.ID, objc.ID, uintptr, *pacContext) uintptr
	loop                      func() uintptr
	run                       func(objc.ID, float64, bool) int32
	invalidate                func(uintptr)
	callback                  uintptr
	keys                      map[string]objc.ID
}

// The callback runs on the requesting thread's private run loop. No Go
// pointer crosses the asynchronous boundary.
type pacContext struct{ version, info, retain, release, describe uintptr }
type pacReply struct {
	proxy *url.URL
	err   error
	done  bool
}

var pacReplies sync.Map

var bindProxy = sync.OnceValue(func() error {
	if openFrameworks() != nil || load() != nil {
		return errProxy
	}
	lib, err := purego.Dlopen("/System/Library/Frameworks/CFNetwork.framework/CFNetwork", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return errProxy
	}
	p := &proxyAPI
	for fn, name := range map[any]string{&p.settings: "CFNetworkCopySystemProxySettings", &p.lookup: "CFNetworkCopyProxiesForURL", &p.executeURL: "CFNetworkExecuteProxyAutoConfigurationURL", &p.executeScript: "CFNetworkExecuteProxyAutoConfigurationScript", &p.loop: "CFRunLoopGetCurrent", &p.run: "CFRunLoopRunInMode", &p.invalidate: "CFRunLoopSourceInvalidate"} {
		addr, err := purego.Dlsym(lib, name)
		if err != nil {
			addr, err = purego.Dlsym(libCF, name)
		}
		if err != nil {
			return errProxy
		}
		purego.RegisterFunc(fn, addr)
	}
	p.keys = make(map[string]objc.ID)
	for _, name := range []string{"TypeKey", "TypeNone", "TypeHTTP", "TypeHTTPS", "TypeSOCKS", "TypeAutoConfigurationURL", "TypeAutoConfigurationJavaScript", "HostNameKey", "PortNumberKey", "AutoConfigurationURLKey", "AutoConfigurationJavaScriptKey"} {
		addr, err := purego.Dlsym(lib, "kCFProxy"+name)
		if err != nil {
			return errProxy
		}
		p.keys[name] = **(**objc.ID)(unsafe.Pointer(&addr))
	}
	p.callback = purego.NewCallback(func(info uintptr, choices objc.ID, cfErr uintptr) uintptr {
		if v, ok := pacReplies.Load(info); ok {
			result := v.(*pacReply)
			if cfErr == 0 {
				result.proxy, result.err = firstProxy(context.Background(), choices, 0)
			}
			result.done = true
		}
		return 0
	})
	return nil
})

// SystemProxy asks CFNetwork to apply the system's bypass list as well as PAC.
func SystemProxy(ctx context.Context, u *url.URL) (out *url.URL, err error) {
	if err = bindProxy(); err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	withPool(func() {
		target := send(class("NSURL"), "URLWithString:", nsString(u.String()))
		settings := proxyAPI.settings()
		if settings == 0 {
			err = errProxy
			return
		}
		defer cfRelease(uintptr(settings))
		if target == 0 {
			err = errProxy
			return
		}
		routes := proxyAPI.lookup(target, settings)
		if routes == 0 {
			err = errProxy
			return
		}
		defer cfRelease(uintptr(routes))
		out, err = firstProxy(ctx, routes, target)
	})
	return
}

func firstProxy(ctx context.Context, choices, target objc.ID) (*url.URL, error) {
	if choices == 0 || send(choices, "count") == 0 {
		return nil, errProxy
	}
	route := send(choices, "objectAtIndex:", 0)
	get := func(key string) objc.ID { return send(route, "objectForKey:", proxyAPI.keys[key]) }
	kind := get("TypeKey")
	is := func(name string) bool { return objc.Send[bool](kind, sel("isEqual:"), proxyAPI.keys["Type"+name]) }
	scheme := "http"
	switch {
	case is("None"):
		return nil, nil
	case is("HTTP"), is("HTTPS"): // HTTPS destinations use CONNECT.
	case is("SOCKS"):
		scheme = "socks5"
	case target != 0 && (is("AutoConfigurationURL") || is("AutoConfigurationJavaScript")):
		api := &proxyAPI
		execute, arg := api.executeURL, get("AutoConfigurationURLKey")
		if is("AutoConfigurationJavaScript") {
			execute, arg = api.executeScript, get("AutoConfigurationJavaScriptKey")
		}
		if arg == 0 {
			return nil, errProxy
		}
		loop := api.loop()
		reply := &pacReply{err: errProxy}
		pacReplies.Store(loop, reply)
		defer pacReplies.Delete(loop)
		source := execute(arg, target, api.callback, &pacContext{info: loop})
		if source == 0 {
			return nil, errProxy
		}
		defer cfRelease(source)
		defer api.invalidate(source)
		mode := nsString("KamiProxy")
		cfRunLoopAddSource(loop, source, uintptr(mode))
		for !reply.done {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if status := api.run(mode, 0.05, true); status == 1 && !reply.done {
				return nil, errProxy
			}
		}
		return reply.proxy, reply.err
	default:
		return nil, errProxy
	}
	host := goString(get("HostNameKey"))
	port := int(send(get("PortNumberKey"), "integerValue"))
	if host == "" || port < 1 || port > 65535 {
		return nil, errProxy
	}
	return &url.URL{Scheme: scheme, Host: net.JoinHostPort(host, strconv.Itoa(port))}, nil
}
