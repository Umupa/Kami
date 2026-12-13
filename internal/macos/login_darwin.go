package macos

import (
	"github.com/ebitengine/purego"
	"sync"
)

var serviceReady = sync.OnceValue(func() bool {
	_, err := purego.Dlopen("/System/Library/Frameworks/ServiceManagement.framework/ServiceManagement", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	return err == nil
})

// LoginStatus distinguishes an enabled item from a pending registration.
func LoginStatus() (enabled, pending bool) {
	if openFrameworks() != nil {
		return
	}
	if !serviceReady() {
		return
	}
	withPool(func() {
		svc := send(class("SMAppService"), "mainAppService")
		if svc == 0 {
			return
		}
		status := send(svc, "status")
		enabled, pending = status == 1, status == 2
	})
	return
}
