//go:build windows

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

const (
	GO_AWAKE_DAEMON     = "GO_AWAKE_DAEMON"
	ES_CONTINUOUS       = 0x80000000
	ES_SYSTEM_REQUIRED  = 0x00000001
	ES_DISPLAY_REQUIRED = 0x00000002
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	if os.Getenv(GO_AWAKE_DAEMON) == "" {
		kill, err := runDaemonProcess(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "daemon start: %s\n", err)
			os.Exit(1)
			return
		}
		defer func() {
			if err := kill(); err != nil {
				fmt.Fprintf(os.Stderr, "daemon kill: %s\n", err)
			}
		}()
	}

	kernel32, err := syscall.LoadDLL("kernel32.dll")
	if err != nil {
		fmt.Fprintf(os.Stderr, "LoadDLL: %s\n", err)
		os.Exit(1)
		return
	}
	defer kernel32.Release()

	setThreadExecutionState := kernel32.MustFindProc("SetThreadExecutionState")
	_, _, err = setThreadExecutionState.Call(ES_CONTINUOUS | ES_SYSTEM_REQUIRED | ES_DISPLAY_REQUIRED)
	if err != nil && err.Error() != "The operation completed successfully." {
		fmt.Fprintf(os.Stderr, "SetThreadExecutionState Call: %s\n", err)
		os.Exit(1)
		return
	}
	defer func() { setThreadExecutionState.Call(ES_CONTINUOUS) }()

	t := time.NewTicker(time.Minute * 30)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func runDaemonProcess(ctx context.Context) (func() error, error) {
	cmd := exec.CommandContext(ctx, os.Args[0], os.Args...)
	cmd.SysProcAttr = &windows.SysProcAttr{
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.DETACHED_PROCESS | windows.CREATE_NO_WINDOW,
		HideWindow:    true,
	}
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	cmd.Env = append(os.Environ(), GO_AWAKE_DAEMON+"=1")

	if err := cmd.Start(); err != nil {
		return nil, err
	}

	os.Exit(0)

	return func() error { return cmd.Process.Kill() }, nil
}
