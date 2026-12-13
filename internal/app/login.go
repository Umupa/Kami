package app

import (
	"encoding/json"
	"strconv"

	"github.com/Umupa/Kami/internal/config"
	"github.com/Umupa/Kami/internal/macos"
	"github.com/egoist/mygo"
)

func (a *app) loginMenuItem() *mygo.MenuItem {
	return &mygo.MenuItem{ID: "login", Label: "开机启动", Type: mygo.MenuItemCheckbox, Click: func(it *mygo.MenuItem, _ *mygo.Window) {
		enabled, pending := macos.LoginStatus()
		it.SetChecked(enabled)
		if pending {
			_ = mygo.Shell.OpenExternal("x-apple.systempreferences:com.apple.LoginItems-Settings.extension")
			return
		}
		if _, err := a.applyOps([]config.Op{{Path: "launchAtLogin", Value: json.RawMessage(strconv.FormatBool(!enabled))}}); err != nil {
			a.panel.Notify("无法保存开机启动设置，请检查配置文件。")
			return
		}
		a.applyLaunchAtLogin(a.store.Snapshot().Config)
	}}
}
func (a *app) applyLaunchAtLogin(c *config.Config) {
	item := a.menu.ItemByID("login")
	if !mygo.App.IsPackaged() {
		item.SetEnabled(false)
		return
	}
	enabled, label := loginState(c.LaunchAtLogin, macos.LoginStatus, mygo.App.SetOpenAtLogin)
	item.SetChecked(enabled)
	item.SetLabel(label)
}

// A pending registration already exists. Registering it again cannot
// grant approval and clicking the menu item should open Settings.
func loginState(want bool, status func() (bool, bool), set func(bool) error) (bool, string) {
	enabled, pending := status()
	var err error
	if (enabled || pending) != want {
		err = set(want)
		enabled, pending = status()
	}
	switch {
	case pending && want:
		return false, "开机启动 · 请在登录项中批准…"
	case err != nil || enabled != want || pending:
		return enabled, "开机启动 · 设置失败，重试"
	default:
		return enabled, "开机启动"
	}
}
