package tools

import (
	"log"
	"os"
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func quiet(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

// tie puts the process in a job object. Windows ends everything in it when the
// last handle closes, which also happens when Cosmic crashes.
func tie(process *os.Process) (kill, release func()) {
	alone := func() { process.Kill() }
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		log.Println("could not create a job object:", err)
		return alone, func() {}
	}
	release = func() { windows.CloseHandle(job) }
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
	if err == nil {
		var handle windows.Handle
		handle, err = windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(process.Pid))
		if err == nil {
			err = windows.AssignProcessToJobObject(job, handle)
			windows.CloseHandle(handle)
		}
	}
	if err != nil {
		// The program may already have ended by itself.
		return alone, release
	}
	return func() { windows.TerminateJobObject(job, 1) }, release
}
