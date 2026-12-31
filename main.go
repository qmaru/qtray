//go:build windows
// +build windows

//go:generate goversioninfo -64 -o resource_windows.syso build/windows/versioninfo.json
package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"qtray/internal/helper"
	"qtray/internal/utils"

	"github.com/getlantern/systray"
)

//go:embed build/windows/app.ico
var iconFS embed.FS

var tray = helper.NewTray()
var config *utils.Config
var iconData []byte

// onExit can run on the Windows message thread while onReady is starting the child.
var (
	processMu  sync.Mutex
	currentCmd *exec.Cmd
	exiting    bool
	done       = make(chan struct{})
)

func init() {
	c, err := utils.LoadConfig("config.json")
	if err != nil {
		tray.ShowMsgBox("config.json not found", helper.WIN_MB_OK)
		return
	}

	config = c
	if config.Icon == "" {
		iconData, err = utils.LoadIcon(iconFS, "build/windows/app.ico")
	} else {
		iconPath := os.ExpandEnv(config.Icon)
		if !filepath.IsAbs(iconPath) {
			iconPath, err = filepath.Abs(iconPath)
		}
		if err == nil {
			iconData, err = os.ReadFile(iconPath)
		}
	}
	if err != nil {
		tray.ShowMsgBox("load icon failed", helper.WIN_MB_OK)
		config = nil
	}
}

func main() {
	if config == nil {
		tray.ShowMsgBox("config is not loaded", helper.WIN_MB_OK)
		return
	}

	// The unelevated launcher must not hold the lock while starting its replacement.
	if config.Admin && !tray.IsAdmin() {
		if tray.ShowMsgBox("Please run as administrator", helper.WIN_MB_OKCANCEL) != 2 {
			if err := tray.AutoElevateSelf(); err != nil {
				tray.ShowMsgBox(fmt.Sprintf("could not start qtray as administrator: %v", err), helper.WIN_MB_OK)
			}
		}
		return
	}

	instanceLock, err := helper.AcquireInstanceLock("qtray")
	if err != nil {
		tray.ShowMsgBox(err.Error(), helper.WIN_MB_OK)
		return
	}
	defer instanceLock.Release()

	systray.Run(onReady, onExit)
}

func onReady() {
	systray.SetIcon(iconData)
	systray.SetTooltip(config.Title)

	menu := utils.NewTrayMenu(config.Title)
	if config.Menus.Open.Target != "" {
		menu.AddOpenItem(config.Menus.Open.Title, config.Menus.Open.Tooltip, func() string {
			return config.Menus.Open.Target
		})
	}
	menu.Finalize()
	quit := menu.GetQuitItem()

	defer systray.Quit()

	start := config.Commands.Start
	title := config.Title
	if title == "" {
		title = filepath.Base(start.Name)
	}
	checked := config.Commands.Check.Name != ""
	if checked {
		running, err := checkTask(context.Background())
		if err != nil {
			tray.ShowMsgBox(fmt.Sprintf("check failed: %v", err), helper.WIN_MB_OK)
			return
		}
		if running {
			tray.ShowMsgBox(fmt.Sprintf("%s is already running", title), helper.WIN_MB_OK)
			<-quit.ClickedCh
			return
		}
	}
	if start.Name == "" {
		tray.ShowMsgBox("start command is required", helper.WIN_MB_OK)
		return
	}
	cmd, err := startProcess(start)
	if err != nil {
		tray.ShowMsgBox(fmt.Sprintf("start %s failed: %v", start.Name, err), helper.WIN_MB_OK)
		return
	}

	// Normal completion must not run stop again in the tray exit callback.
	defer func() {
		processMu.Lock()
		currentCmd = nil
		processMu.Unlock()
	}()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var ready chan error
	if checked {
		ready = make(chan error, 1)
		go func() { ready <- waitForState(ctx, true) }()
	} else {
		go tray.ShowMsgBox(fmt.Sprintf("%s: command launched (PID %d)", title, cmd.Process.Pid), helper.WIN_MB_OK)
	}

	finished := done
	for {
		select {
		case err := <-ready:
			ready = nil
			if err != nil {
				if finished == nil {
					tray.ShowMsgBox(fmt.Sprintf("%s: command completed; no running task confirmed", title), helper.WIN_MB_OK)
					return
				}
				go tray.ShowMsgBox(fmt.Sprintf("%s: startup not confirmed: %v", title, err), helper.WIN_MB_OK)
			} else {
				go tray.ShowMsgBox(fmt.Sprintf("%s started successfully", title), helper.WIN_MB_OK)
			}
		case <-finished:
			finished = nil
			if cmd.ProcessState == nil || !cmd.ProcessState.Success() {
				cancel()
				tray.ShowMsgBox(fmt.Sprintf("%s: command failed (%v)", title, cmd.ProcessState), helper.WIN_MB_OK)
				return
			}
			// A successful launcher can exit before its task is ready.
			if ready != nil {
				continue
			}
			if checked {
				running, err := checkTask(ctx)
				if err != nil {
					tray.ShowMsgBox(fmt.Sprintf("check failed: %v", err), helper.WIN_MB_OK)
					continue
				}
				if running {
					continue
				}
			}
			tray.ShowMsgBox(fmt.Sprintf("%s: command completed", title), helper.WIN_MB_OK)
			if !checked && config.Commands.Stop.Name != "" {
				continue // A separate stop command can manage a detached task.
			}
			return
		case <-quit.ClickedCh:
			cancel()
			stopped, err := stopCurrentProcess()
			if err != nil {
				tray.ShowMsgBox(fmt.Sprintf("%s: stop not confirmed: %v", title, err), helper.WIN_MB_OK)
			} else if stopped {
				tray.ShowMsgBox(fmt.Sprintf("%s stopped successfully", title), helper.WIN_MB_OK)
			}
			return
		}
	}
}

func checkTask(ctx context.Context) (bool, error) {
	err := utils.RunCommand(ctx, config.Commands.Check)
	if _, ok := errors.AsType[*exec.ExitError](err); ok {
		return false, nil
	}
	return err == nil, err
}

// Probe immediately, then retry only while a start or stop is in progress.
func waitForState(ctx context.Context, wantRunning bool) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	for {
		running, err := checkTask(ctx)
		if err != nil || running == wantRunning {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func startProcess(start utils.Command) (*exec.Cmd, error) {
	cmd, err := utils.NewCommand(context.Background(), start)
	if err != nil {
		return nil, err
	}
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	processMu.Lock()
	defer processMu.Unlock()
	if exiting {
		return nil, errors.New("qtray is exiting")
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	currentCmd = cmd
	go func() {
		_ = cmd.Wait() // ProcessState is available to both callers after done closes.
		close(done)
	}()
	return cmd, nil
}

func onExit() {
	_, _ = stopCurrentProcess()
}

func stopCurrentProcess() (bool, error) {
	processMu.Lock()
	defer processMu.Unlock()
	exiting = true
	cmd := currentCmd
	if cmd == nil {
		return false, nil
	}
	currentCmd = nil
	ctx := context.Background()
	checked := config.Commands.Check.Name != ""
	stop := config.Commands.Stop
	select {
	case <-done:
		if cmd.ProcessState == nil || !cmd.ProcessState.Success() {
			return false, nil
		}
		if !checked {
			if stop.Name == "" {
				return false, nil
			}
			err := utils.RunCommand(ctx, stop)
			return err == nil, err
		}
		running, err := checkTask(ctx)
		if err != nil || !running {
			return false, err
		}
		if stop.Name == "" {
			return false, errors.New("launcher has exited and no stop command is configured")
		}
	default:
	}
	if stop.Name != "" && utils.RunCommand(ctx, stop) == nil {
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
	}
	select {
	case <-done:
	default:
		if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			return false, err
		}
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			return false, errors.New("timed out waiting for process exit")
		}
	}
	if checked {
		err := waitForState(ctx, false)
		return err == nil, err
	}
	if cmd.ProcessState == nil || !cmd.ProcessState.Exited() {
		return false, errors.New("could not confirm process exit")
	}
	return true, nil
}
