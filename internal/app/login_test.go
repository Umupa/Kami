package app

import (
	"errors"
	"testing"
)

func TestLoginState(t *testing.T) {
	enabled, pending := false, false
	calls := 0
	status := func() (bool, bool) { return enabled, pending }
	set := func(v bool) error { calls++; pending = v; return nil }
	if checked, label := loginState(true, status, set); checked || label != "开机启动 · 请在登录项中批准…" || calls != 1 {
		t.Fatal(checked, label, calls)
	}
	loginState(true, status, set)
	if calls != 1 {
		t.Fatal("registered a pending item twice")
	}
	enabled, pending = true, false
	if checked, label := loginState(true, status, set); !checked || label != "开机启动" || calls != 1 {
		t.Fatal("lost approval")
	}
	failed := func(bool) error { return errors.New("registration refused") }
	if checked, label := loginState(false, status, failed); !checked || label != "开机启动 · 设置失败，重试" {
		t.Fatal("misreported disabled login item")
	}
}
