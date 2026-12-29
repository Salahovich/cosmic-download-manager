// Package power keeps the computer awake, and lets it sleep or shut down.
package power

import (
	"log"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32        = windows.NewLazySystemDLL("kernel32.dll")
	createRequest   = kernel32.NewProc("PowerCreateRequest")
	setRequest      = kernel32.NewProc("PowerSetRequest")
	clearRequest    = kernel32.NewProc("PowerClearRequest")
	setSuspendState = windows.NewLazySystemDLL("powrprof.dll").NewProc("SetSuspendState")
)

var awake struct {
	sync.Mutex
	request uintptr
	on      bool
}

// KeepAwake stops the computer from going to sleep on its own. The screen may
// still turn off, and the person can still send the computer to sleep.
func KeepAwake(on bool) {
	awake.Lock()
	defer awake.Unlock()
	if awake.on == on {
		return
	}
	if awake.request == 0 {
		reason, err := windows.UTF16PtrFromString("Cosmic is downloading")
		if err != nil {
			return
		}
		// REASON_CONTEXT with a simple text.
		context := struct {
			version, flags uint32
			text           *uint16
			rest           [2]uintptr
		}{flags: 1, text: reason}
		request, _, err := createRequest.Call(uintptr(unsafe.Pointer(&context)))
		if windows.Handle(request) == windows.InvalidHandle || request == 0 {
			log.Println("could not ask Windows to stay awake:", err)
			return
		}
		awake.request = request
	}
	change := clearRequest
	if on {
		change = setRequest
	}
	const systemRequired = 1
	if ok, _, err := change.Call(awake.request, systemRequired); ok == 0 {
		log.Println("could not change whether Windows stays awake:", err)
		return
	}
	awake.on = on
}

// Sleep sends the computer to sleep.
func Sleep() error {
	if err := mayShutDown(); err != nil {
		return err
	}
	if ok, _, err := setSuspendState.Call(0, 0, 0); ok == 0 {
		return err
	}
	return nil
}

// ShutDown turns the computer off. Programs with unsaved work can still stop it.
func ShutDown() error {
	folder, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	command := exec.Command(filepath.Join(folder, "shutdown.exe"), "/s", "/t", "0")
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return command.Run()
}

// mayShutDown turns on a right that every person has, but that is off at first.
func mayShutDown() error {
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &token); err != nil {
		return err
	}
	defer token.Close()
	name, err := windows.UTF16PtrFromString("SeShutdownPrivilege")
	if err != nil {
		return err
	}
	rights := windows.Tokenprivileges{PrivilegeCount: 1}
	rights.Privileges[0].Attributes = windows.SE_PRIVILEGE_ENABLED
	if err := windows.LookupPrivilegeValue(nil, name, &rights.Privileges[0].Luid); err != nil {
		return err
	}
	return windows.AdjustTokenPrivileges(token, false, &rights, 0, nil, nil)
}
