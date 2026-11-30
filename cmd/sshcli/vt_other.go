//go:build !windows

package main

// enableVirtualTerminal : les terminaux Unix interprètent déjà les séquences ANSI.
func enableVirtualTerminal() (restore func()) { return func() {} }
