package installer

import (
	"os"
	"strings"
	"testing"
)

func TestUpgradeRunSuppressesBrowser(t *testing.T) {
	data, err := os.ReadFile("evergate.iss")
	if err != nil {
		t.Fatal(err)
	}
	script := string(data)
	if !strings.Contains(script, `Parameters: "--autostart"; Description: "立即启动 EverGate"; Flags: nowait postinstall skipifsilent; Check: IsUpgrade`) {
		t.Fatal("upgrade run entry must launch with --autostart and be selected only for upgrades")
	}
	if !strings.Contains(script, `Description: "立即启动 EverGate"; Flags: nowait postinstall; Check: IsFreshInstall`) {
		t.Fatal("fresh-install run entry must remain browser-opening")
	}
	if !strings.Contains(script, "UpgradeInstall := FileExists(ExpandConstant('{#ProgramRoot}\\evergate.exe'))") {
		t.Fatal("installer must capture upgrade state before replacing the executable")
	}
}
