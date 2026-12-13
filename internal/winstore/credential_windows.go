//go:build windows

package winstore

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

const (
	credTypeGeneric         = 1
	credPersistLocalMachine = 2
	errorNotFound           = syscall.Errno(1168)
)

type winFiletime struct{ Low, High uint32 }
type winCredential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        winFiletime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

func credentialTarget(accountID string) *uint16 {
	p, _ := syscall.UTF16PtrFromString("InstaBoxControlCenter:" + accountID)
	return p
}

// SaveCredential stores the API key in the current Windows user's Credential Manager.
// The key is never written to SQLite or application log files.
func (s *Store) SaveCredential(accountID, secret string) error {
	if accountID == "" || secret == "" {
		return fmt.Errorf("credential identity and secret are required")
	}
	blob := []byte(secret)
	target := credentialTarget(accountID)
	comment, _ := syscall.UTF16PtrFromString("InstaBox Control Center API credential")
	username, _ := syscall.UTF16PtrFromString("InstaBox API key")
	c := winCredential{Type: credTypeGeneric, TargetName: target, Comment: comment, CredentialBlobSize: uint32(len(blob)), CredentialBlob: &blob[0], Persist: credPersistLocalMachine, UserName: username}
	adv := syscall.NewLazyDLL("advapi32.dll")
	ok, _, callErr := adv.NewProc("CredWriteW").Call(uintptr(unsafe.Pointer(&c)), 0)
	runtime.KeepAlive(blob)
	runtime.KeepAlive(target)
	runtime.KeepAlive(comment)
	runtime.KeepAlive(username)
	runtime.KeepAlive(c)
	if ok == 0 {
		return fmt.Errorf("Windows Credential Manager write failed: %v", callErr)
	}
	return nil
}

func (s *Store) LoadCredential(accountID string) (string, error) {
	target := credentialTarget(accountID)
	var ptr uintptr
	adv := syscall.NewLazyDLL("advapi32.dll")
	ok, _, callErr := adv.NewProc("CredReadW").Call(uintptr(unsafe.Pointer(target)), credTypeGeneric, 0, uintptr(unsafe.Pointer(&ptr)))
	runtime.KeepAlive(target)
	if ok == 0 {
		if callErr == errorNotFound {
			return "", nil
		}
		return "", fmt.Errorf("Windows Credential Manager read failed: %v", callErr)
	}
	defer adv.NewProc("CredFree").Call(ptr)
	c := (*winCredential)(unsafe.Pointer(ptr))
	if c.CredentialBlobSize == 0 || c.CredentialBlobSize > 8192 || c.CredentialBlob == nil {
		return "", fmt.Errorf("stored credential has an invalid size")
	}
	return string(unsafe.Slice(c.CredentialBlob, int(c.CredentialBlobSize))), nil
}

func (s *Store) DeleteCredential(accountID string) error {
	target := credentialTarget(accountID)
	adv := syscall.NewLazyDLL("advapi32.dll")
	ok, _, callErr := adv.NewProc("CredDeleteW").Call(uintptr(unsafe.Pointer(target)), credTypeGeneric, 0)
	runtime.KeepAlive(target)
	if ok == 0 && callErr != errorNotFound {
		return fmt.Errorf("Windows Credential Manager delete failed: %v", callErr)
	}
	return nil
}
