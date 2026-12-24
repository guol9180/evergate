//go:build windows

package desktop

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestNamedSingleInstance(t *testing.T) {
	name := fmt.Sprintf(`Local\EverGate-Test-%d`, time.Now().UnixNano())
	release, acquired, err := acquireSingleInstance(name)
	if err != nil || !acquired {
		t.Fatalf("first acquire: acquired=%v err=%v", acquired, err)
	}
	secondRelease, second, err := acquireSingleInstance(name)
	if err != nil {
		t.Fatalf("second acquire: %v", err)
	}
	if second {
		t.Fatal("second acquire should be rejected")
	}
	secondRelease()
	release()

	reacquiredRelease, reacquired, err := acquireSingleInstance(name)
	if err != nil || !reacquired {
		t.Fatalf("reacquire: acquired=%v err=%v", reacquired, err)
	}
	reacquiredRelease()
}

func TestAcquireSingleInstanceScopedByDataDir(t *testing.T) {
	dirA, dirB := t.TempDir(), t.TempDir()
	releaseA, acquiredA, err := AcquireSingleInstance(dirA)
	if err != nil || !acquiredA {
		t.Fatalf("first data dir: acquired=%v err=%v", acquiredA, err)
	}
	defer releaseA()
	secondRelease, second, err := AcquireSingleInstance(dirA)
	if err != nil {
		t.Fatalf("same data dir second acquire: %v", err)
	}
	if second {
		secondRelease()
		t.Fatal("same data dir must be rejected while first instance holds the mutex")
	}
	releaseB, acquiredB, err := AcquireSingleInstance(dirB)
	if err != nil || !acquiredB {
		t.Fatalf("different data dir: acquired=%v err=%v", acquiredB, err)
	}
	releaseB()
}

func TestTrayCommandsInvokeActions(t *testing.T) {
	var opens, datas, configs, restarts, exits atomic.Int32
	previous := trayActions
	trayActions = TrayActions{
		OpenAdmin:  func() { opens.Add(1) },
		OpenData:   func() { datas.Add(1) },
		OpenConfig: func() { configs.Add(1) },
		Restart:    func() { restarts.Add(1) },
		Exit:       func() { exits.Add(1) },
	}
	t.Cleanup(func() { trayActions = previous })

	runTrayCommand(menuOpen)
	runTrayCommand(menuData)
	runTrayCommand(menuConfig)
	runTrayCommand(menuRestart)
	runTrayCommand(menuExit)
	time.Sleep(10 * time.Millisecond)
	if opens.Load() != 1 || datas.Load() != 1 || configs.Load() != 1 || restarts.Load() != 1 || exits.Load() != 1 {
		t.Fatalf("actions opens=%d data=%d config=%d restarts=%d exits=%d", opens.Load(), datas.Load(), configs.Load(), restarts.Load(), exits.Load())
	}
}

// 左键与键盘选择直接打开管理台，右键才弹菜单：托盘事件必须在入口处就分流。
func TestTrayEventActionKeepsLeftClickForAdminAndRightClickForMenu(t *testing.T) {
	for name, event := range map[string]uint32{
		"left click": wmLButtonUp,
		"select":     ninSelect,
		"key select": ninKeySelect,
	} {
		command, showMenu := trayEventAction(event)
		if command != menuOpen || showMenu {
			t.Fatalf("%s: command=%d showMenu=%v, want menuOpen without menu", name, command, showMenu)
		}
	}
	if command, showMenu := trayEventAction(wmRButtonUp); command != 0 || !showMenu {
		t.Fatalf("right click: command=%d showMenu=%v, want menu only", command, showMenu)
	}
	if command, showMenu := trayEventAction(0xFFFF); command != 0 || showMenu {
		t.Fatalf("unknown event: command=%d showMenu=%v, want ignored", command, showMenu)
	}
}

func TestTrayClickGateDebouncesDuplicateCallbacks(t *testing.T) {
	var gate trayClickGate
	base := time.Unix(1_700_000_000, 0)
	if !gate.allow(base) {
		t.Fatal("first click must be allowed")
	}
	if gate.allow(base.Add(10 * time.Millisecond)) {
		t.Fatal("duplicate callback inside debounce window must be ignored")
	}
	if !gate.allow(base.Add(trayOpenDebounce)) {
		t.Fatal("click after debounce window must be allowed")
	}
}

func TestRevealPathSelectsExistingLog(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "evergate.log")
	if err := os.WriteFile(logPath, []byte("log"), 0o600); err != nil {
		t.Fatal(err)
	}
	previous := startDetachedCommand
	var gotName string
	var gotArgs []string
	startDetachedCommand = func(name string, args ...string) error {
		gotName = name
		gotArgs = append([]string(nil), args...)
		return nil
	}
	t.Cleanup(func() { startDetachedCommand = previous })

	if err := RevealPath(logPath); err != nil {
		t.Fatal(err)
	}
	if gotName != "explorer.exe" || !reflect.DeepEqual(gotArgs, []string{"/select," + logPath}) {
		t.Fatalf("command = %q %#v", gotName, gotArgs)
	}
}

func TestRevealPathRejectsMissingFileAndReportsCommandFailure(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.log")
	if err := RevealPath(missing); err == nil || !strings.Contains(err.Error(), "unavailable") {
		t.Fatalf("missing file error = %v", err)
	}

	logPath := filepath.Join(t.TempDir(), "evergate.log")
	if err := os.WriteFile(logPath, []byte("log"), 0o600); err != nil {
		t.Fatal(err)
	}
	previous := startDetachedCommand
	startDetachedCommand = func(string, ...string) error { return errors.New("explorer failed") }
	t.Cleanup(func() { startDetachedCommand = previous })
	if err := RevealPath(logPath); err == nil || !strings.Contains(err.Error(), "explorer failed") {
		t.Fatalf("command error = %v", err)
	}
}
