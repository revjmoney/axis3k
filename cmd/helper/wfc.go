package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/term"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/sysoptools"
)

// cmdWFC handles `helper wfc password [--clear] [--config DIR]`.
func cmdWFC(args []string) {
	if len(args) == 0 || args[0] != "password" {
		fmt.Fprintln(os.Stderr, "Usage: helper wfc password [--clear] [--config DIR]")
		os.Exit(2)
	}
	configDir := filepath.Join(".", "configs")
	clear := false
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--clear", "-clear":
			clear = true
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
	if clear {
		if err := clearWFCPassword(configDir); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("WFC password cleared: the tools menu and local login no longer ask for one.")
		return
	}
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		fmt.Fprintln(os.Stderr, "Error: run this in a terminal so the password is not echoed.")
		os.Exit(1)
	}
	fmt.Print("New WFC password: ")
	a, err := term.ReadPassword(fd)
	fmt.Println()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	fmt.Print("Same again: ")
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
	if err := setWFCPassword(configDir, string(a)); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("WFC password set.")
}

// setWFCPassword stores the bcrypt hash of pw as wfcPasswordHash.
func setWFCPassword(configDir, pw string) error {
	if pw == "" {
		return errors.New("the password is empty")
	}
	h, err := sysoptools.HashPassword(pw)
	if err != nil {
		return err
	}
	_, err = config.UpdateServerConfig(configDir, func(c *config.ServerConfig) error {
		c.WFCPasswordHash = h
		return nil
	})
	return err
}

// clearWFCPassword removes wfcPasswordHash.
func clearWFCPassword(configDir string) error {
	_, err := config.UpdateServerConfig(configDir, func(c *config.ServerConfig) error {
		if c.WFCPasswordHash == "" {
			return config.ErrNoChange
		}
		c.WFCPasswordHash = ""
		return nil
	})
	if errors.Is(err, config.ErrNoChange) {
		return nil
	}
	return err
}
