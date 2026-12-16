// Package app runs the menu bar app: its lifecycle, the tray, the watch on
// config.json, and the entry points the panel adds.
package app

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/egoist/mygo"
	// MyGo's own strings in Simplified Chinese.
	_ "github.com/egoist/mygo/locales/zh-Hans"

	"github.com/Umupa/Kami/internal/capture"
	"github.com/Umupa/Kami/internal/config"
	"github.com/Umupa/Kami/internal/design"
	"github.com/Umupa/Kami/internal/hotkey"
	"github.com/Umupa/Kami/internal/llm"
	"github.com/Umupa/Kami/internal/macos"
	"github.com/Umupa/Kami/internal/mode"
	"github.com/Umupa/Kami/internal/panel"
	"github.com/Umupa/Kami/internal/selection"
)

// app is the running application. Menu and tray methods are safe from any
// goroutine; everything else is set up before the event loop starts.
type app struct {
	registered   config.Shortcuts
	hasShortcuts bool
	log          *slog.Logger
	configDir    string
	store        *config.Store
	tray         *mygo.Tray
	menu         *mygo.Menu
	panel        *panel.Panel
	hotkeys      *hotkey.Manager
	// doubleTaps are the shortcuts that are double taps, each with its
	// action. Main thread only.
	doubleTaps  []doubleTap
	tapping     bool
	clipboard   *macos.Pasteboard
	capturer    *capture.Capturer
	asked       map[string]bool
	tested      panel.Connection
	undoVersion []byte
	// screenAtLaunch is whether Screen Recording was granted at launch: a
	// grant after takes effect from the next.
	screenAtLaunch   bool
	readingSelection bool
	// undo is config.json before the last operator edit.
	undo []byte
	// statusIcon and brokenIcon are the symbols of the menu's status lines;
	// nil when they could not be installed. conn is what they say of the
	// model, and checks counts the checks so a stale one is dropped. Main
	// thread only.
	statusIcon, brokenIcon, updateIcon *macos.StatusMenuItem
	// updates is what Kami knows of a newer version of itself.
	updates          *updates
	conn             connection
	checks, requests int
	cancelCheck      context.CancelFunc
	// Dock starts hidden. Only actual setting changes update the native policy.
	dockVisible         bool
	setActivationPolicy func(mygo.ActivationPolicy)
}

// Run starts the app and returns when it quits. A second launch returns at
// once and leaves the running instance in charge.
func Run() error {
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	// The app is written in Simplified Chinese only, so MyGo's own controls
	// and menu items speak it too.
	mygo.App.SetLanguages("zh-Hans")

	if err := design.LoadFont(); err != nil {
		return err
	}

	dataDir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return err
	}
	logDir, err := mygo.App.Path(mygo.PathLogs)
	if err != nil {
		logDir = dataDir
	}
	a := &app{log: openLog(logDir, mygo.IsDev()), configDir: dataDir, setActivationPolicy: mygo.App.SetActivationPolicy}
	a.log.Info("launch", "version", mygo.App.Version(), "dev", mygo.IsDev())

	if err := config.Prepare(dataDir); err != nil {
		a.log.Error("prepare config", "err", err)
	}
	a.store = config.NewStore(filepath.Join(dataDir, config.FileName), mode.Check)
	a.logSnapshot(a.store.Snapshot())

	ctx, stop := context.WithCancel(context.Background())
	mygo.App.OnSecondInstance(func([]string, string) {
		if a.panel != nil {
			a.showPanel()
		}
	})
	mygo.App.OnActivate(func(bool) {
		if a.panel != nil {
			a.showPanel()
		}
	})
	mygo.App.WhenReady(func() { a.ready(ctx) })
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		stop()
		if a.tray != nil {
			a.tray.Destroy()
		}
	})
	return mygo.App.Run()
}

func (a *app) ready(ctx context.Context) {
	a.updates = newUpdates(a.log, a.showUpdate)
	a.panel = panel.New(panel.Deps{
		Store:  a.store,
		Client: func(config.Model) llm.Client { return llm.HTTP{} },
		Log:    a.log,
		// Canned replies hide the first run, so only on request.
		Demo: mygo.IsDev() && os.Getenv("KAMI_DEMO") == "1",
		Operator: panel.Operator{
			State: a.operatorState,
			Apply: a.applyVersion,
			Undo:  a.undoOps,
			Run:   a.runAction,
		},
		AgentPrompt: a.agentPrompt,
		NotesDir: func(c *config.Config) string {
			home, _ := os.UserHomeDir()
			return c.Notes(a.configDir, home)
		},
		Trash:             macos.Trash,
		BeginRequest:      a.beginRequest,
		Tested:            a.testedModel,
		Asked:             func(id string) bool { return a.asked[id] },
		RevealConfig:      mygo.Shell.ShowItemInFolder,
		InstallHint:       installHint(),
		Permissions:       a.permissionStates,
		RequestPermission: a.requestPermission,
		Relaunch:          func() { mygo.App.Relaunch() },
		OnDismiss:         func() { macos.SetDefaultBool("setupDismissed", true) },
		Dismissed:         macos.DefaultBool("setupDismissed"),
		Updates: panel.Updates{
			Offer:   a.updates.Offer,
			State:   a.updates.State,
			Install: a.updates.Install,
			Later:   a.updates.Later,
			Skip:    a.updates.Skip,
			Restart: func() { a.panel.Relaunch() },
			Check:   a.updates.Check,
			Version: mygo.App.Version(),
		},
		OnBusy: func(busy bool) {
			if a.tray != nil {
				a.tray.SetIcon(trayIcon(busy), true)
			}
		},
	})
	a.hotkeys = hotkey.NewManager(a.log)
	a.capturer = capture.New(a.log, a.captured)
	a.screenAtLaunch = macos.ScreenAccess()
	a.log.Info("screen recording access", "allowed", a.screenAtLaunch)
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { a.cancelProbe(); a.capturer.Close() })

	// The menu keeps entry points and the local Dock preference.
	const agentLabel, checkLabel, restartLabel = "复制提示词", "检查更新…", "重新启动 Kami"
	for label, symbol := range map[string]string{
		agentLabel: "doc.on.clipboard", checkLabel: "arrow.down.circle", restartLabel: "arrow.clockwise",
		showDockLabel: "dock.rectangle", hideDockLabel: "dock.rectangle",
	} {
		if cleanup, err := macos.InstallMenuItemSymbol(label, symbol); err != nil {
			a.log.Error("menu icon", "label", label, "err", err)
		} else {
			mygo.App.OnQuit(cleanup)
		}
	}
	// The running version shows beside the item that looks for a newer one.
	if cleanup, err := macos.InstallMenuItemBadge(checkLabel, mygo.App.Version()); err != nil {
		a.log.Error("menu version", "err", err)
	} else {
		mygo.App.OnQuit(cleanup)
	}
	// The status lines are found by the titles they are created with.
	const statusTitle, brokenTitle, updateTitle = "Kami 状态", "Kami 配置", "Kami 更新"
	for _, w := range []struct {
		icon  **macos.StatusMenuItem
		title string
	}{{&a.statusIcon, statusTitle}, {&a.brokenIcon, brokenTitle}, {&a.updateIcon, updateTitle}} {
		if s, err := macos.WatchStatusMenuItem(w.title); err != nil {
			a.log.Error("status menu icon", "err", err)
		} else {
			*w.icon = s
			mygo.App.OnQuit(s.Close)
		}
	}
	a.menu = mygo.NewMenu([]*mygo.MenuItem{
		{ID: "status", Label: statusTitle, Click: func(*mygo.MenuItem, *mygo.Window) { a.panel.OpenModel(); a.showPanel() }},
		{ID: "broken", Label: brokenTitle, Hidden: true, Click: func(*mygo.MenuItem, *mygo.Window) { a.panel.OpenModel(); a.showPanel() }},
		{ID: "update", Label: updateTitle, Hidden: true, Click: func(*mygo.MenuItem, *mygo.Window) {
			a.panel.ShowUpdate()
			a.showPanel()
		}},
		mygo.Separator(),
		{ID: "show", Label: "显示面板", Click: func(*mygo.MenuItem, *mygo.Window) { a.showPanel() }},
		{ID: "capture", Label: "截图识别", Click: func(*mygo.MenuItem, *mygo.Window) { a.startCapture() }},
		mygo.Separator(),
		{ID: "recheck", Label: "重新检查连接", Click: func(*mygo.MenuItem, *mygo.Window) {
			if m := a.store.Snapshot().Config.Model; m != nil {
				a.check(*m)
				a.showStatus()
			} else {
				a.panel.OpenModel()
				a.showPanel()
			}
		}},
		{Label: "模型设置…", Click: func(*mygo.MenuItem, *mygo.Window) { a.panel.OpenModel(); a.showPanel() }},
		{ID: "permissions", Label: "权限…", Click: func(*mygo.MenuItem, *mygo.Window) { a.panel.OpenPermissions(); a.showPanel() }},
		{Label: "打开配置文件…", Click: func(*mygo.MenuItem, *mygo.Window) { _ = mygo.Shell.OpenPath(a.store.Path()) }},
		{ID: "conflict", Hidden: true, Label: "快捷键冲突", Click: func(*mygo.MenuItem, *mygo.Window) { _ = mygo.Shell.OpenPath(a.store.Path()) }},
		a.loginMenuItem(), a.dockMenuItem(),
		// The agent can look into Kami at any time, not only on a first run.
		{Label: agentLabel, Click: func(*mygo.MenuItem, *mygo.Window) { mygo.Clipboard.WriteText(a.agentPrompt()) }},
		mygo.Separator(),
		// Input Monitoring and Screen Recording grants apply from the next
		// launch.
		{Label: checkLabel, Click: func(*mygo.MenuItem, *mygo.Window) {
			a.updates.Check()
			a.panel.ShowUpdate()
			a.showPanel()
		}},
		{Label: restartLabel, Click: func(*mygo.MenuItem, *mygo.Window) { a.panel.Relaunch() }},
		{Label: "退出 Kami", Role: mygo.RoleQuit},
	})
	tray, err := mygo.NewTray(mygo.TrayOptions{
		Icon:           trayIcon(false),
		IconIsTemplate: true,
		ToolTip:        "Kami",
		Menu:           a.menu,
	})
	if err != nil {
		// Without a tray icon the app has no visible way to quit.
		a.log.Error("tray", "err", err)
		mygo.App.Quit()
		return
	}
	a.tray = tray
	initial := a.store.Snapshot()
	first := initial.Config.Model == nil
	// A first run asks for nothing before the user has seen the app.

	a.showSnapshot(initial)
	a.capturer.SetLanguages(initial.Config.MyLanguage, initial.Config.ForeignLanguage)
	a.applyShortcuts(initial.Config)
	a.applyLaunchAtLogin(initial.Config)
	a.applyDock(initial.Config)
	a.store.Subscribe(func(s config.Snapshot) {
		a.logSnapshot(s)
		mygo.RunOnMain(func() {
			s := a.store.Snapshot()
			a.panel.ApplyConfig(s.Config)
			a.showSnapshot(s)
			a.capturer.SetLanguages(s.Config.MyLanguage, s.Config.ForeignLanguage)
			a.applyShortcuts(s.Config)
			a.applyLaunchAtLogin(s.Config)
			a.applyDock(s.Config)
		})
	})
	go a.watchConfig(ctx)
	go a.updates.run(ctx)
	if first && !macos.DefaultBool("setupDismissed") {
		a.showPanel()
	}
}

// applyShortcuts registers the global shortcuts of c.
func (a *app) applyShortcuts(c *config.Config) {
	if a.hasShortcuts && a.registered == c.Shortcuts {
		return
	}
	a.registered = c.Shortcuts
	a.hasShortcuts = true
	a.log.Info("apply shortcuts", "panel", c.Shortcuts.Panel, "selection", c.Shortcuts.Selection, "capture", c.Shortcuts.Capture)
	bindings := []hotkey.Binding{
		{Name: "panel", Shortcut: c.Shortcuts.Panel, Action: a.togglePanel},
		{Name: "selection", Shortcut: c.Shortcuts.Selection, Action: a.importSelection},
		{Name: "capture", Shortcut: c.Shortcuts.Capture, Action: a.startCapture},
	}
	failed := a.hotkeys.Apply(bindings)
	message := ""
	if len(failed) > 0 {
		message = "快捷键 " + strings.Join(failed, "、") + " 无法注册，请检查冲突或修改配置"
	}
	a.panel.ShortcutWarning(message)
	conflict := a.menu.ItemByID("conflict")
	conflict.SetVisible(message != "")
	if message != "" {
		conflict.SetLabel(message)
	}
	// The menu shows the combinations; a double tap has no way to be shown
	// there.
	for id, shortcut := range map[string]string{"show": c.Shortcuts.Panel, "capture": c.Shortcuts.Capture} {
		acc := ""
		if sc, err := config.ParseShortcut(shortcut); err == nil && !sc.IsZero() && sc.Double == 0 {
			acc = hotkey.Accelerator(sc)
		}
		a.menu.ItemByID(id).SetAccelerator(acc)
	}
	a.doubleTaps = a.doubleTaps[:0]
	for _, b := range bindings {
		if sc, err := config.ParseShortcut(b.Shortcut); err == nil && sc.Double != 0 {
			a.doubleTaps = append(a.doubleTaps, doubleTap{
				tap:    &hotkey.DoubleTap{Mod: sc.Double, Window: hotkey.DoubleTapWindow},
				action: b.Action,
			})
		}
	}
	label := "权限…"
	if len(a.doubleTaps) > 0 {
		a.watchKeys()
		if !a.tapping {
			label = "权限… · 双击快捷键未开启"
		}
	}
	a.menu.ItemByID("permissions").SetLabel(label)
}

// doubleTap is a shortcut that is a double tap, and what it does.
type doubleTap struct {
	tap    *hotkey.DoubleTap
	action func()
}

// startCapture hides the panel and freezes the screen for a region.
func (a *app) startCapture() {
	if a.captureBusy() || a.readingSelection {
		return
	}
	a.panel.Hide()
	a.capturer.Start()
}

// captured takes a capture's result: text goes to the panel, no text or a
// failure becomes a notice there, a cancel does nothing.
func (a *app) captured(r capture.Result) {
	switch {
	case r.Canceled:
	case errors.Is(r.Err, macos.ErrNoScreenAccess):
		a.panel.OpenPermissions()
		a.showPanel()
	case r.Err != nil:
		a.log.Warn("capture", "err", r.Err)
		a.panel.Notify("截图识别失败，请检查屏幕录制权限并重试。")
	case r.Text == "":
		a.panel.ImportCaptured("")
	default:
		a.panel.ImportCaptured(r.Text)
	}
}

// importSelection reads the selection of the frontmost app and shows the
// panel with it; pressed while the panel shows, it hides the panel. It runs
// on the main thread, where the keyboard layout is read.
func (a *app) importSelection() {
	if a.captureBusy() || a.readingSelection {
		return
	}
	if a.panel.Visible() && !a.panel.Pinned() {
		a.panel.Hide()
		return
	}
	if !macos.AXTrusted() {
		a.panel.OpenPermissions()
		a.showPanel()
		return
	}
	if a.clipboard == nil {
		pb, err := macos.GeneralPasteboard()
		if err != nil {
			a.log.Error("pasteboard", "err", err)
			a.showPanel()
			return
		}
		a.clipboard = pb
	}
	r := &selection.Reader{Sys: selection.NewSystem(a.clipboard, macos.KeyCodeFor('c')), Log: a.log}
	a.readingSelection = true
	go func() {
		start := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		text := r.Read(ctx)
		a.log.Info("selection read", "found", text != "", "ms", time.Since(start).Milliseconds())
		mygo.RunOnMain(func() { a.readingSelection = false; a.panel.Import(text) })
	}()
}

// watchKeys starts the event tap that sees double taps, once Input
// Monitoring is granted.
func (a *app) watchKeys() {
	if a.tapping || len(a.doubleTaps) == 0 || !macos.ListenAccess() {
		return
	}
	err := macos.WatchKeys(func(ev macos.KeyEvent) {
		if len(a.doubleTaps) == 0 {
			return
		}
		now, mods := time.Now(), hotkey.ModifiersOf(ev.Flags)
		for _, d := range a.doubleTaps {
			if d.tap.Feed(now, mods, ev.KeyDown) {
				d.action()
			}
		}
	})
	if err != nil {
		a.log.Warn("watch keys", "err", err)
		return
	}
	a.tapping = true
	if a.menu != nil {
		a.menu.ItemByID("permissions").SetLabel("权限…")
	}
}

// watchConfig reloads the store whenever config.json changes, until ctx ends.
// A watch that fails or ends, as when the directory is removed, is started
// again after a pause.
func (a *app) watchConfig(ctx context.Context) {
	for ctx.Err() == nil {
		w, err := mygo.WatchFiles(ctx, a.store.Path(), mygo.FileWatchOptions{})
		if err == nil {
			a.store.Reload()
			for {
				if _, err = w.Next(ctx); err != nil {
					break
				}
				a.store.Reload()
			}
			w.Close()
		}
		if ctx.Err() != nil {
			return
		}
		a.log.Warn("config watch stopped", "err", err)
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
			_ = config.Prepare(a.configDir)
		}
	}
}

// showSnapshot shows a configuration in the menu, and checks the model's
// connection when the model changed. Main thread only.
func (a *app) showSnapshot(s config.Snapshot) {
	m := s.Config.Model
	if !reflect.DeepEqual(m, a.conn.model) {
		a.cancelProbe()
		a.conn = connection{model: m}
		if m != nil {
			if reflect.DeepEqual(m, a.tested.Model) {
				a.conn = connection{model: m, known: true, reply: a.tested.Reply, took: a.tested.Took}
				a.tested = panel.Connection{}
			} else {
				a.check(*m)
			}
		}
	}
	a.showStatus()
}

func (a *app) testedModel(result panel.Connection) {
	if result.Model == nil {
		a.tested = panel.Connection{}
		return
	}
	if reflect.DeepEqual(a.conn.model, result.Model) {
		a.cancelProbe()
		a.conn.known = true
		a.conn.reply = result.Reply
		a.conn.took = result.Took
		a.conn.err = result.Err
		a.showStatus()
	} else if result.Err == nil {
		a.tested = result
	}
}

func (a *app) beginRequest(m config.Model) func(error) {
	a.requests++
	seq, check := a.requests, a.checks
	return func(err error) {
		if seq == a.requests && check == a.checks && reflect.DeepEqual(&m, a.conn.model) {
			a.requestEnded(err)
		}
	}
}

func (a *app) cancelProbe() {
	a.checks++
	if a.cancelCheck != nil {
		a.cancelCheck()
		a.cancelCheck = nil
	}
}

// checkTimeout bounds the check of a newly configured model.
const checkTimeout = 30 * time.Second

// check sends the model a ping, as `Kami check` does, so the menu can say
// whether it answers before the user sends anything.
func (a *app) check(m config.Model) {
	a.cancelProbe()
	a.conn.known = false
	a.conn.reply = ""
	a.conn.err = nil
	if m.APIKey == "" && m.Auth != config.AuthNone {
		return
	}
	n := a.checks
	ctx, cancel := context.WithTimeout(context.Background(), checkTimeout)
	a.cancelCheck = cancel
	go func() {
		defer cancel()
		reply, took, err := llm.Ping(ctx, llm.HTTP{}, m, m.APIKey)
		a.log.Info("model check", "ok", err == nil, "ms", took.Milliseconds())
		mygo.RunOnMain(func() {
			if n == a.checks {
				a.cancelCheck = nil
				a.conn.reply, a.conn.took = llm.Redact(reply, m), took
				a.conn.known, a.conn.err = true, err
				a.showStatus()
			}
		})
	}()
}

// requestEnded updates the connection from a request the user sent. Main
// thread only.
func (a *app) requestEnded(err error) {
	if a.conn.model == nil || !tellsConnection(err) {
		return
	}
	a.cancelProbe() // a check still running is older news
	a.conn.known, a.conn.err = true, err
	a.showStatus()
}

// showUpdate shows the newer version in the menu. Main thread only.
func (a *app) showUpdate() {
	if a.panel != nil {
		a.panel.UpdateChanged()
	}
	if a.menu == nil {
		return
	}
	s, _ := a.updates.State()
	label := a.updates.menuLabel()
	item := a.menu.ItemByID("update")
	item.SetVisible(label != "")
	if label == "" {
		return
	}
	item.SetLabel(label)
	if a.updateIcon != nil {
		symbol, tint := "arrow.down.circle", macos.TintNone
		switch s.Phase {
		case panel.UpdateReady:
			symbol = "arrow.clockwise.circle"
		case panel.UpdateFailed:
			symbol, tint = "exclamationmark.circle.fill", macos.TintOrange
		}
		a.updateIcon.SetSymbol(symbol, tint)
	}
}

// showStatus puts the model and its connection at the top of the menu, with
// a line for a broken config.json. Main thread only.
func (a *app) showStatus() {
	model, broken, tooltip := menuStatus(a.store.Snapshot(), a.conn)
	a.menu.ItemByID("status").SetLabel(model.label)
	if a.statusIcon != nil {
		a.statusIcon.SetSymbol(model.symbol, model.tint)
	}
	item := a.menu.ItemByID("broken")
	item.SetVisible(broken != nil)
	if broken != nil {
		item.SetLabel(broken.label)
		if a.brokenIcon != nil {
			a.brokenIcon.SetSymbol(broken.symbol, broken.tint)
		}
	}
	a.tray.SetToolTip(tooltip)
	a.panel.SetConnection(panel.Connection{Model: a.conn.model, Known: a.conn.known, Err: a.conn.err, Reply: a.conn.reply, Took: a.conn.took})
}

func (a *app) logSnapshot(s config.Snapshot) {
	if s.Err != nil {
		a.log.Warn("config has errors, retaining usable settings")
		return
	}
	a.log.Info("config loaded", "model", s.Config.Model != nil, "modes", len(s.Config.Modes))
}

// All panel entry points wait for the capture that owns the keyboard.
func (a *app) captureBusy() bool { return a.capturer != nil && a.capturer.Busy() }
func (a *app) showPanel() {
	if !a.captureBusy() {
		a.panel.Show()
	}
}
func (a *app) togglePanel() {
	if !a.captureBusy() && !a.readingSelection {
		a.panel.Toggle()
	}
}
