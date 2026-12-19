package main

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/term"

	"github.com/ViSiON-3/vision-3-bbs/internal/sysoptools"
)

// cmdSysop handles "helper sysop password [--reset] [--config DIR]".
func cmdSysop(args []string) {
	if len(args) == 0 || args[0] != "password" {
		fmt.Fprintln(os.Stderr, "Usage: helper sysop password [--reset] [--config DIR]")
		os.Exit(2)
	}
	configDir := filepath.Join(".", "configs")
	reset := false
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--reset", "-reset":
			reset = true
		case "--config", "-config":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "--config needs a folder")
				os.Exit(2)
			}
			i++
			configDir = args[i]
		default:
			fmt.Fprintf(os.Stderr, "Unknown option %s\n", args[i])
			os.Exit(2)
		}
	}
	if reset {
		if err := sysoptools.ResetTerminalPassword(configDir); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("SysOp terminal password reset to the default (%s).\n", sysoptools.DefaultTerminalPassword)
		return
	}
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		fmt.Fprintln(os.Stderr, "Error: run this in a terminal so the password is not echoed.")
		os.Exit(1)
	}
	fmt.Print("New SysOp terminal password: ")
	a, err := term.ReadPassword(fd)
	fmt.Println()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	fmt.Print("Confirm new password: ")
	b, err := term.ReadPassword(fd)
	fmt.Println()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	if string(a) != string(b) {
		fmt.Fprintln(os.Stderr, "The two entries do not match; nothing changed.")
		os.Exit(1)
	}
	if err := sysoptools.SetTerminalPassword(configDir, string(a)); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("SysOp terminal password updated.")
}
