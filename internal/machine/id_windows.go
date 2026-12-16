package machine

import (
	"syscall"
	"unsafe"
)

// wow6464Key reads the 64-bit view of the registry, where the identifier lives.
const wow6464Key = 0x0100

// ID returns the identifier of this computer, or "" when it cannot be read.
func ID() string {
	path, err := syscall.UTF16PtrFromString(`SOFTWARE\Microsoft\Cryptography`)
	if err != nil {
		return ""
	}
	name, err := syscall.UTF16PtrFromString("MachineGuid")
	if err != nil {
		return ""
	}
	var key syscall.Handle
	if syscall.RegOpenKeyEx(syscall.HKEY_LOCAL_MACHINE, path, 0, syscall.KEY_QUERY_VALUE|wow6464Key, &key) != nil {
		return ""
	}
	defer func() { _ = syscall.RegCloseKey(key) }()
	var buf [128]uint16
	var kind uint32
	size := uint32(unsafe.Sizeof(buf))
	if syscall.RegQueryValueEx(key, name, nil, &kind, (*byte)(unsafe.Pointer(&buf[0])), &size) != nil || kind != syscall.REG_SZ {
		return ""
	}
	return syscall.UTF16ToString(buf[:])
}
