package uiprovider

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	advapi     = windows.NewLazySystemDLL("advapi32.dll")
	credWrite  = advapi.NewProc("CredWriteW")
	credRead   = advapi.NewProc("CredReadW")
	credDelete = advapi.NewProc("CredDeleteW")
	credFree   = advapi.NewProc("CredFree")
)

const (
	credGeneric         = 1
	persistLocalMachine = 2 // Current user, across logon sessions on this computer.
	maxBlob             = 5 * 512
)

// CREDENTIALW from wincred.h. Generic credentials hold opaque bytes.
type credential struct {
	flags, kind             uint32
	target, comment         *uint16
	lastWritten             windows.Filetime
	size                    uint32
	blob                    *byte
	persist, attributeCount uint32
	attributes              unsafe.Pointer
	alias, user             *uint16
}

func targetName(id string) *uint16 {
	name, _ := windows.UTF16PtrFromString("Cover/UIProvider/" + id) // validated ASCII ID
	return name
}

func store(id, key string) error {
	if len(key) > maxBlob {
		return errCredential
	}
	data := []byte(key)
	defer clear(data)
	user, _ := windows.UTF16PtrFromString("Cover")
	c := credential{kind: credGeneric, target: targetName(id), size: uint32(len(data)), blob: &data[0], persist: persistLocalMachine, user: user}
	ok, _, _ := credWrite.Call(uintptr(unsafe.Pointer(&c)), 0)
	if ok == 0 {
		return errCredential
	}
	return nil
}

func load(id string) (string, error) {
	var c *credential
	ok, _, _ := credRead.Call(uintptr(unsafe.Pointer(targetName(id))), credGeneric, 0, uintptr(unsafe.Pointer(&c)))
	if ok == 0 || c == nil {
		return "", errCredential
	}
	defer credFree.Call(uintptr(unsafe.Pointer(c)))
	if c.size == 0 || c.size > maxBlob || c.blob == nil {
		return "", errCredential
	}
	data := unsafe.Slice(c.blob, c.size)
	defer clear(data)
	return string(data), nil
}

func deleteCredential(id string) error {
	ok, _, err := credDelete.Call(uintptr(unsafe.Pointer(targetName(id))), credGeneric, 0)
	if ok == 0 && err != windows.ERROR_NOT_FOUND {
		return errCredential
	}
	return nil
}
