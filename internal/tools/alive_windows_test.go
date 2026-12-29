package tools

import "golang.org/x/sys/windows"

func alive(pid int) bool {
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(handle)
	state, _ := windows.WaitForSingleObject(handle, 0)
	return state == uint32(windows.WAIT_TIMEOUT)
}
