package localsites

import (
	"errors"
	"net"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func projectCommand(p Project) *exec.Cmd {
	cmd := exec.Command("cmd.exe")
	cmd.Dir = p.Folder
	cmd.SysProcAttr = &syscall.SysProcAttr{
		// The command goes to cmd.exe exactly as typed, without Go's quoting.
		CmdLine:       `cmd.exe /D /S /C "` + p.Command + `"`,
		CreationFlags: windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_SUSPENDED,
	}
	return cmd
}

// Each run gets a job object, which covers every process the command starts.
var jobs = struct {
	sync.Mutex
	byPID map[int]windows.Handle
}{byPID: map[int]windows.Handle{}}

func adopt(cmd *exec.Cmd) error {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return err
	}
	// If the launcher dies, its projects stop with it and free their ports.
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)))
	if err == nil {
		var process windows.Handle
		process, err = windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
		if err == nil {
			err = windows.AssignProcessToJobObject(job, process)
			windows.CloseHandle(process)
		}
	}
	if err == nil {
		err = resumeProject(uint32(cmd.Process.Pid))
	}
	if err != nil {
		windows.CloseHandle(job)
		return err
	}
	jobs.Lock()
	defer jobs.Unlock()
	jobs.byPID[cmd.Process.Pid] = job
	return nil
}

// Start the shell suspended so its first child inherits the job. Go closes
// the initial thread handle, so reopen that thread after assigning the job.
func resumeProject(pid uint32) error {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(snapshot)

	entry := windows.ThreadEntry32{Size: uint32(unsafe.Sizeof(windows.ThreadEntry32{}))}
	for err = windows.Thread32First(snapshot, &entry); err == nil; err = windows.Thread32Next(snapshot, &entry) {
		if entry.OwnerProcessID != pid {
			continue
		}
		thread, err := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, entry.ThreadID)
		if err != nil {
			return err
		}
		defer windows.CloseHandle(thread)
		_, err = windows.ResumeThread(thread)
		return err
	}
	return err
}

func processGroupAlive(pid int) bool {
	jobs.Lock()
	defer jobs.Unlock()
	job, known := jobs.byPID[pid]
	if !known {
		return false
	}
	var use struct {
		TotalUserTime, TotalKernelTime, ThisPeriodUserTime, ThisPeriodKernelTime  int64
		TotalPageFaultCount, TotalProcesses, ActiveProcesses, TerminatedProcesses uint32
	}
	err := windows.QueryInformationJobObject(job, windows.JobObjectBasicAccountingInformation, uintptr(unsafe.Pointer(&use)), uint32(unsafe.Sizeof(use)), nil)
	if err == nil && use.ActiveProcesses > 0 {
		return true
	}
	windows.CloseHandle(job)
	delete(jobs.byPID, pid)
	return false
}

// signalGroup always ends the run at once. Windows has no polite stop signal
// for programs that don't share a console with the launcher.
func signalGroup(pid int, _ bool) error {
	jobs.Lock()
	defer jobs.Unlock()
	if job, known := jobs.byPID[pid]; known {
		return windows.TerminateJobObject(job, 1)
	}
	return nil
}

func lockInstance(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	err = windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, new(windows.Overlapped))
	if err != nil {
		file.Close()
		return nil, ErrRunning
	}
	return file, nil
}

// askToStop has nothing to do: every Windows launcher accepts a shutdown request.
func askToStop() {}

// portFree also accepts a timeout: Windows retries a refused local connection
// for longer than the launcher waits.
func portFree(err error) bool {
	var timeout net.Error
	return errors.Is(err, windows.WSAECONNREFUSED) || errors.As(err, &timeout) && timeout.Timeout()
}

func portTaken(err error) bool { return errors.Is(err, windows.WSAEADDRINUSE) }

func noIPv6(err error) bool {
	return errors.Is(err, windows.WSAEAFNOSUPPORT) || errors.Is(err, windows.WSAEADDRNOTAVAIL)
}

// searchPath needs no help on Windows, where every program gets the full PATH.
func searchPath() string { return os.Getenv("PATH") }

func detached(path string, args ...string) *exec.Cmd {
	cmd := exec.Command(path, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP}
	return cmd
}
