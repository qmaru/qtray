//go:build windows
// +build windows

package helper

import (
	"fmt"
	"syscall"

	"golang.org/x/sys/windows"
)

type InstanceLock struct {
	handle windows.Handle
}

func AcquireInstanceLock(name string) (*InstanceLock, error) {
	namePtr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}

	handle, err := windows.CreateMutex(nil, false, namePtr)
	if err == windows.ERROR_ALREADY_EXISTS {
		windows.CloseHandle(handle)
		return nil, fmt.Errorf("another qtray instance is already running")
	}
	if err != nil {
		return nil, fmt.Errorf("cannot acquire qtray instance lock: %w", err)
	}
	return &InstanceLock{handle: handle}, nil
}

func (lock *InstanceLock) Release() {
	if lock != nil && lock.handle != 0 {
		windows.CloseHandle(lock.handle)
		lock.handle = 0
	}
}
