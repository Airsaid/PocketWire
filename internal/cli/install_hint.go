package cli

import "runtime"

type tool int

const (
	toolADB tool = iota
	toolTailscale
	toolScrcpy
)

var installCommands = map[tool]map[string]string{
	toolADB: {
		"darwin":  "brew install --cask android-platform-tools",
		"linux":   "sudo apt install adb",
		"windows": "winget install Google.PlatformTools",
	},
	toolTailscale: {
		"darwin":  "brew install --cask tailscale",
		"linux":   "curl -fsSL https://tailscale.com/install.sh | sh",
		"windows": "winget install Tailscale.Tailscale",
	},
	toolScrcpy: {
		"darwin":  "brew install scrcpy",
		"linux":   "sudo apt install scrcpy",
		"windows": "winget install Genymobile.scrcpy",
	},
}

// installHint returns the install command for t on this OS, wrapped in backticks.
// Other Unix systems get the Linux command.
func installHint(t tool) string {
	cmd, ok := installCommands[t][runtime.GOOS]
	if !ok {
		cmd = installCommands[t]["linux"]
	}
	return "`" + cmd + "`"
}
