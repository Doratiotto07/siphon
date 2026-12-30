//go:build !windows

package main

type trayCallbacks struct {
	lang              string
	autostart         bool
	onShow            func()
	onPauseAll        func()
	onResumeAll       func()
	onToggleAutostart func()
	onQuit            func()
}

type systemTray struct{}

func acquireSingleInstance() (func(), bool)           { return func() {}, false }
func signalExistingInstance()                         {}
func startSystemTray(_ trayCallbacks) *systemTray     { return &systemTray{} }
func (t *systemTray) updateStatus(_ int, _ float64)   {}
func (t *systemTray) updateSettings(_ string, _ bool) {}
func (t *systemTray) showBalloon(_, _ string)         {}
func (t *systemTray) stop()                           {}
