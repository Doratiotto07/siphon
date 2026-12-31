//go:build !windows

package main

func ensureDirInUserPath(_ string) error {
	return nil
}
