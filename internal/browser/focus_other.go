//go:build !windows

package browser

func focusExistingAdminWindow() bool { return false }
