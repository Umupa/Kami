package app

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/Umupa/Kami/internal/macos"
	"github.com/Umupa/Kami/internal/panel"
)

// Kami looks for a newer version a little after it starts and then every
// few hours (requirements F14). MyGo's Updater checks the signed manifest of
// the latest GitHub release, downloads and verifies the archive, and swaps
// the bundle; the new version runs once Kami restarts. A bundle swapped
// under the running app fails macOS's permission checks until then, so the
// download starts only when the user asks for the restart.
const (
	updateFirstCheck = 5 * time.Second
	updateEvery      = 6 * time.Hour
	updateCheckLimit = 30 * time.Second
	updateLimit      = 10 * time.Minute
)

// skippedUpdate is the user default holding the version the user skipped.
const skippedUpdate = "skippedUpdate"

// updates holds what Kami knows of a newer version. The checks and the
// download write it on their goroutines; the panel and the menu read it on
// the main thread.
type updates struct {
	log *slog.Logger
	// changed runs on the main thread after the state changes.
	changed func()

	mu      sync.Mutex
	found   *mygo.Update
	state   panel.UpdateState
	later   bool
	skipped string
	// asked is the phase of a check the user asked for while no newer
	// version is known; 0 once they close its screen.
	asked               panel.UpdatePhase
	checking, dismissed bool
}

func newUpdates(log *slog.Logger, changed func()) *updates {
	return &updates{log: log, changed: changed, skipped: macos.DefaultString(skippedUpdate)}
}

// run checks for a newer version until ctx ends. Builds without updates,
// such as `mygo dev`, never check.
func (u *updates) run(ctx context.Context) {
	if !mygo.Updater.Enabled() {
		u.log.Info("updates disabled for this build")
		return
	}
	wait := updateFirstCheck
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = updateEvery
		u.check(ctx, false)
	}
}

// Check joins the scheduled check if it is already in flight.
func (u *updates) Check() {
	u.check(context.Background(), true)
}

func (u *updates) beginCheck(manual bool) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.state.Phase == panel.UpdateDownloading || u.state.Phase == panel.UpdateReady {
		return false
	}
	if manual {
		u.asked = panel.UpdateChecking
		u.dismissed = false
	}
	if u.checking {
		return false
	}
	u.checking = true
	return true
}

func (u *updates) check(ctx context.Context, manual bool) {
	start := u.beginCheck(manual)
	if manual {
		mygo.RunOnMain(u.changed)
	}
	if !start {
		return
	}
	go func() {
		found, phase := u.probe(ctx)
		if u.finishCheck(found, phase, mygo.App.Version()) {
			mygo.RunOnMain(u.changed)
		}
	}()
}

func (u *updates) probe(ctx context.Context) (*mygo.Update, panel.UpdatePhase) {
	if !mygo.Updater.Enabled() {
		if mygo.App.IsPackaged() && !mygo.IsDev() {
			return nil, panel.UpdateReadOnly
		}
		return nil, panel.UpdateUnsupported
	}
	ctx, cancel := context.WithTimeout(ctx, updateCheckLimit)
	defer cancel()
	found, err := mygo.Updater.Check(ctx)
	if err != nil {
		u.log.Warn("update check failed")
		return nil, panel.UpdateCheckFailed
	}
	return found, panel.UpdateLatest
}

// An install may have started from an earlier offer while the network
// was busy. Only that installer may advance the state from then on.
func (u *updates) finishCheck(found *mygo.Update, phase panel.UpdatePhase, current string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.checking = false
	dismissed := u.dismissed
	u.dismissed = false
	sameFailure := u.state.Phase == panel.UpdateFailed && found != nil && found.Version == u.state.Version
	if u.state.Phase == panel.UpdateDownloading || u.state.Phase == panel.UpdateReady || sameFailure {
		u.asked = 0
		return false
	}
	asked := u.asked == panel.UpdateChecking
	if found != nil {
		if u.state.Version != found.Version {
			u.later = dismissed
		}
		u.found = found
		u.state = panel.UpdateState{Phase: panel.UpdateAvailable, Current: current, Version: found.Version, Notes: found.Notes}
	}
	if u.state.Phase != 0 {
		u.asked = 0
	} else if asked {
		u.asked = phase
	}
	return asked || found != nil
}

// State returns the newer version, or else the check the user asked for;
// false when there is neither.
func (u *updates) State() (panel.UpdateState, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return shown(u.state, u.asked, mygo.App.Version())
}

func shown(s panel.UpdateState, asked panel.UpdatePhase, current string) (panel.UpdateState, bool) {
	switch {
	case s.Phase != 0:
		return s, true
	case asked != 0:
		return panel.UpdateState{Phase: asked, Current: current}, true
	}
	return s, false
}

// Offer returns the newer version to show as the panel opens.
func (u *updates) Offer() (panel.UpdateState, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.state, offered(u.state, u.later, u.skipped)
}

// offered reports whether the panel offers s as it opens: not once the user
// put it off for this run, nor a version they skipped before downloading it.
func offered(s panel.UpdateState, later bool, skipped string) bool {
	switch {
	case s.Phase == 0, later:
		return false
	case s.Phase == panel.UpdateAvailable, s.Phase == panel.UpdateFailed:
		return s.Version != skipped
	}
	return true
}

// Install downloads the newer version and puts it in place.
func (u *updates) Install() {
	u.mu.Lock()
	found := u.found
	if found == nil || u.state.Phase == panel.UpdateDownloading || u.state.Phase == panel.UpdateReady {
		u.mu.Unlock()
		return
	}
	u.state.Phase, u.state.Progress = panel.UpdateDownloading, -1
	u.mu.Unlock()
	u.changed()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), updateLimit)
		defer cancel()
		err := found.Install(ctx, func(done, total int64) {
			if total <= 0 {
				return
			}
			u.mu.Lock()
			progress := min(1.0, max(0.0, float64(done)/float64(total)))
			if u.found != found || u.state.Phase != panel.UpdateDownloading || int(progress*100) <= int(u.state.Progress*100) {
				u.mu.Unlock()
				return
			}
			u.state.Progress = progress
			u.mu.Unlock()
			mygo.RunOnMain(u.changed)
		})
		u.mu.Lock()
		if err != nil {
			u.log.Error("update install failed", "version", found.Version)
			u.state.Phase = panel.UpdateFailed
		} else {
			u.log.Info("update installed", "version", found.Version)
			u.state.Phase = panel.UpdateReady
		}
		u.mu.Unlock()
		mygo.RunOnMain(u.changed)
	}()
}

// Later puts the newer version off for this run, and closes a check.
func (u *updates) Later() {
	u.mu.Lock()
	u.later = true
	u.dismissed = u.checking
	u.asked = 0
	u.mu.Unlock()
}

// Skip puts the newer version off until a later one comes out.
func (u *updates) Skip() {
	u.mu.Lock()
	u.skipped = u.state.Version
	u.mu.Unlock()
	macos.SetDefaultString(skippedUpdate, u.skipped)
	u.changed()
}

// menuLabel is the menu bar's item for the newer version; empty hides it.
func (u *updates) menuLabel() string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return updateLabel(u.state, u.skipped)
}

func updateLabel(s panel.UpdateState, skipped string) string {
	switch s.Phase {
	case panel.UpdateAvailable:
		if s.Version == skipped {
			return ""
		}
		return "更新到 " + s.Version + "…"
	case panel.UpdateDownloading:
		if s.Progress < 0 {
			return "正在下载更新…"
		}
		return fmt.Sprintf("正在下载更新 %d%%", int(s.Progress*100))
	case panel.UpdateReady:
		return "重启以完成更新"
	case panel.UpdateFailed:
		if s.Version == skipped {
			return ""
		}
		return "更新失败，重试…"
	}
	return ""
}
