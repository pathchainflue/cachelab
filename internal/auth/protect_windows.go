//go:build windows

package auth

import (
	"fmt"
	"syscall"
	"unsafe"
)

type dataBlob struct {
	cbData uint32
	pbData *byte
}

var (
	crypt32       = syscall.NewLazyDLL("crypt32.dll")
	kernel32      = syscall.NewLazyDLL("kernel32.dll")
	procProtect   = crypt32.NewProc("CryptProtectData")
	procUnprotect = crypt32.NewProc("CryptUnprotectData")
	procLocalFree = kernel32.NewProc("LocalFree")
)

func protect(plain []byte) ([]byte, error) {
	in := blobFrom(plain)
	var out dataBlob
	const cryptProtectUIForbidden = 0x1
	r, _, err := procProtect.Call(
		uintptr(unsafe.Pointer(&in)),
		0, 0, 0, 0, cryptProtectUIForbidden,
		uintptr(unsafe.Pointer(&out)),
	)
	if r == 0 {
		return nil, fmt.Errorf("DPAPI CryptProtectData: %v", err)
	}
	defer localFree(out.pbData)
	return blobTo(out), nil
}

func unprotect(blob []byte) ([]byte, error) {
	in := blobFrom(blob)
	var out dataBlob
	r, _, err := procUnprotect.Call(
		uintptr(unsafe.Pointer(&in)),
		0, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(&out)),
	)
	if r == 0 {
		return nil, fmt.Errorf("DPAPI CryptUnprotectData: %v", err)
	}
	defer localFree(out.pbData)
	return blobTo(out), nil
}

func blobFrom(b []byte) dataBlob {
	if len(b) == 0 {
		return dataBlob{}
	}
	return dataBlob{cbData: uint32(len(b)), pbData: &b[0]}
}

func blobTo(b dataBlob) []byte {
	if b.cbData == 0 || b.pbData == nil {
		return nil
	}
	src := unsafe.Slice(b.pbData, b.cbData)
	out := make([]byte, len(src))
	copy(out, src)
	return out
}

func localFree(p *byte) {
	if p != nil {
		procLocalFree.Call(uintptr(unsafe.Pointer(p)))
	}
}
