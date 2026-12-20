//go:build windows

package fsops

import (
	"syscall"
	"unsafe"
)

type DiskUsage struct {
	TotalBytes uint64 `json:"total_bytes"`
	FreeBytes  uint64 `json:"free_bytes"`
}

var (
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	procGetDiskFreeSpaceEx = kernel32.NewProc("GetDiskFreeSpaceExW")
)

func StatDisk(path string) DiskUsage {
	ptr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return DiskUsage{}
	}
	var freeBytesAvail, totalBytes, totalFree uint64
	r1, _, _ := procGetDiskFreeSpaceEx.Call(
		uintptr(unsafe.Pointer(ptr)),
		uintptr(unsafe.Pointer(&freeBytesAvail)),
		uintptr(unsafe.Pointer(&totalBytes)),
		uintptr(unsafe.Pointer(&totalFree)),
	)
	if r1 == 0 {
		return DiskUsage{}
	}
	return DiskUsage{
		TotalBytes: totalBytes,
		FreeBytes:  freeBytesAvail,
	}
}
