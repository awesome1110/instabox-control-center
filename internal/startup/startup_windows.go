//go:build windows

package startup

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

const (
	hkeyCurrentUser   = uintptr(0x80000001)
	keyQueryValue     = uintptr(0x0001)
	keySetValue       = uintptr(0x0002)
	regSZ             = uint32(1)
	errorFileNotFound = uintptr(2)
	maxValueBytes     = uint32(64 * 1024)
)

var advapi = syscall.NewLazyDLL("advapi32.dll")

func registryKey() *uint16 {
	p, _ := syscall.UTF16PtrFromString(`Software\Microsoft\Windows\CurrentVersion\Run`)
	return p
}

func valueName() *uint16 {
	p, _ := syscall.UTF16PtrFromString("InstaBoxControlCenter")
	return p
}

// Set enables or removes the per-user Windows logon entry. It does not require
// administrator privileges and never writes an entry under HKLM.
func Set(enabled, minimized bool) error {
	if !enabled {
		return remove()
	}
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate application executable: %w", err)
	}
	command := RunCommand(executable, minimized)
	value, err := syscall.UTF16FromString(command)
	if err != nil {
		return fmt.Errorf("encode startup command: %w", err)
	}
	key := registryKey()
	var handle uintptr
	var disposition uint32
	create, _, _ := advapi.NewProc("RegCreateKeyExW").Call(
		hkeyCurrentUser,
		uintptr(unsafe.Pointer(key)),
		0, 0, 0,
		keySetValue,
		0,
		uintptr(unsafe.Pointer(&handle)),
		uintptr(unsafe.Pointer(&disposition)),
	)
	runtime.KeepAlive(key)
	if create != 0 {
		return fmt.Errorf("open Windows startup registry key: %w", syscall.Errno(create))
	}
	defer advapi.NewProc("RegCloseKey").Call(handle)
	name := valueName()
	data := unsafe.Slice((*byte)(unsafe.Pointer(&value[0])), len(value)*2)
	result, _, _ := advapi.NewProc("RegSetValueExW").Call(
		handle,
		uintptr(unsafe.Pointer(name)),
		0,
		uintptr(regSZ),
		uintptr(unsafe.Pointer(&data[0])),
		uintptr(len(data)),
	)
	runtime.KeepAlive(value)
	runtime.KeepAlive(data)
	runtime.KeepAlive(name)
	if result != 0 {
		return fmt.Errorf("write Windows startup setting: %w", syscall.Errno(result))
	}
	return nil
}

func remove() error {
	key := registryKey()
	var handle uintptr
	result, _, _ := advapi.NewProc("RegOpenKeyExW").Call(
		hkeyCurrentUser,
		uintptr(unsafe.Pointer(key)),
		0,
		keySetValue,
		uintptr(unsafe.Pointer(&handle)),
	)
	runtime.KeepAlive(key)
	if result == errorFileNotFound {
		return nil
	}
	if result != 0 {
		return fmt.Errorf("open Windows startup registry key: %w", syscall.Errno(result))
	}
	defer advapi.NewProc("RegCloseKey").Call(handle)
	name := valueName()
	result, _, _ = advapi.NewProc("RegDeleteValueW").Call(handle, uintptr(unsafe.Pointer(name)))
	runtime.KeepAlive(name)
	if result != 0 && result != errorFileNotFound {
		return fmt.Errorf("remove Windows startup setting: %w", syscall.Errno(result))
	}
	return nil
}

// Current reports whether the Run entry points to this exact executable.
// A stale entry left by moving the EXE is not reported as enabled.
func Current() (enabled, minimized bool, err error) {
	key := registryKey()
	var handle uintptr
	result, _, _ := advapi.NewProc("RegOpenKeyExW").Call(
		hkeyCurrentUser,
		uintptr(unsafe.Pointer(key)),
		0,
		keyQueryValue,
		uintptr(unsafe.Pointer(&handle)),
	)
	runtime.KeepAlive(key)
	if result == errorFileNotFound {
		return false, false, nil
	}
	if result != 0 {
		return false, false, fmt.Errorf("read Windows startup setting: %w", syscall.Errno(result))
	}
	defer advapi.NewProc("RegCloseKey").Call(handle)
	name := valueName()
	var typ uint32
	var size uint32
	result, _, _ = advapi.NewProc("RegQueryValueExW").Call(handle, uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&typ)), 0, uintptr(unsafe.Pointer(&size)))
	runtime.KeepAlive(name)
	if result == errorFileNotFound {
		return false, false, nil
	}
	if result != 0 {
		return false, false, fmt.Errorf("query Windows startup setting: %w", syscall.Errno(result))
	}
	if typ != regSZ || size < 2 || size > maxValueBytes || size%2 != 0 {
		return false, false, fmt.Errorf("Windows startup setting has an invalid registry type or size")
	}
	data := make([]uint16, size/2)
	result, _, _ = advapi.NewProc("RegQueryValueExW").Call(handle, uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&data[0])), uintptr(unsafe.Pointer(&size)))
	runtime.KeepAlive(data)
	runtime.KeepAlive(name)
	if result != 0 {
		return false, false, fmt.Errorf("read Windows startup command: %w", syscall.Errno(result))
	}
	command := syscall.UTF16ToString(data)
	executable, exeErr := os.Executable()
	if exeErr != nil {
		return false, false, exeErr
	}
	enabled, minimized = MatchCommand(strings.TrimSpace(command), executable)
	return enabled, minimized, nil
}
