//go:build windows
// +build windows

//go:generate goversioninfo -64 -o resource_windows.syso build/windows/versioninfo.json
package main

import (
	"embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"syscall"

	"qtray/internal/helper"
	"qtray/internal/utils"

	"github.com/getlantern/systray"
)

//go:embed build/windows/app.ico
var iconFS embed.FS

var currentCmd *exec.Cmd
var tray = helper.NewTray()
var config *utils.Config
var iconData []byte
var startedByTray bool
var stopping atomic.Bool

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

	instanceLock, err := helper.AcquireInstanceLock("qtray")
	if err != nil {
		tray.ShowMsgBox("qtray is already running", helper.WIN_MB_OK)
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

	if config.Admin {
		if !tray.IsAdmin() {
			result := tray.ShowMsgBox("Please run as administrator", helper.WIN_MB_OKCANCEL)
			if result == 2 {
				systray.Quit()
				return
			}
			tray.AutoElevateSelf()
			systray.Quit()
			return
		}
	}

	if config.Commands.Check.Name != "" {
		if err := utils.RunCommand(config.Commands.Check); err == nil {
			serviceName := filepath.Base(config.Commands.Start.Name)
			if serviceName == "." {
				serviceName = "service"
			}
			tray.ShowMsgBox(fmt.Sprintf("check: %s is already running", serviceName), helper.WIN_MB_OK)
			go waitForQuit(quit)
			return
		} else if !isCommandExit(err) {
			tray.ShowMsgBox(fmt.Sprintf("check failed: %v; starting it", err), helper.WIN_MB_OK)
		}
	}

	if config.Commands.Start.Name == "" {
		tray.ShowMsgBox("process name is required", helper.WIN_MB_OK)
		systray.Quit()
		return
	}

	cmd, waitCh, err := RunProcess(config.Commands.Start.Name, config.Commands.Start.Path, config.Commands.Start.Args)
	if err != nil {
		tray.ShowMsgBox(fmt.Sprintf("start %s failed: %v", config.Commands.Start.Name, err), helper.WIN_MB_OK)
		systray.Quit()
		return
	}

	currentCmd = cmd
	startedByTray = true

	go waitForQuit(quit)

	go func() {
		waitErr := <-waitCh
		if waitErr != nil && !stopping.Load() {
			tray.ShowMsgBox(fmt.Sprintf("process exited with error: %v", waitErr), helper.WIN_MB_OK)
		}
		systray.Quit()
	}()

	title := config.Title
	if title == "" {
		title = "service"
	}
	tray.ShowMsgBox(fmt.Sprintf("%s started successfully", title), helper.WIN_MB_OK)
}

func onExit() {
	stopping.Store(true)

	if startedByTray && config.Commands.Stop.Name != "" {
		defer func() {
			if err := utils.RunCommand(config.Commands.Stop); err != nil {
				stopCurrentProcess()
			}
		}()
		return
	}
	stopCurrentProcess()
}

func stopCurrentProcess() {
	if !startedByTray {
		return
	}
	if currentCmd != nil && currentCmd.Process != nil {
		_ = currentCmd.Process.Signal(syscall.SIGTERM)
		_ = currentCmd.Process.Kill()
	}
}

func waitForQuit(quit *systray.MenuItem) {
	<-quit.ClickedCh
	systray.Quit()
}

func isCommandExit(err error) bool {
	var exitErr *exec.ExitError
	return errors.As(err, &exitErr)
}

func RunProcess(name, path string, args []string) (*exec.Cmd, <-chan error, error) {
	exePath, err := utils.BuildExePath(name, path)
	if err != nil {
		return nil, nil, err
	}
	replacedArgs := utils.ExpandArgs(args)

	cmd := exec.Command(exePath, replacedArgs...)
	cmd.Dir = filepath.Dir(exePath)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}

	err = cmd.Start()
	if err != nil {
		return nil, nil, fmt.Errorf("start %s failed: %v", name, err)
	}

	waitCh := make(chan error, 1)
	go func() {
		waitCh <- cmd.Wait()
		close(waitCh)
	}()

	return cmd, waitCh, nil
}
