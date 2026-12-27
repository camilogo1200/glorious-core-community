//go:build !windows

package keyboard

func CheckAccess() error { return nil }
