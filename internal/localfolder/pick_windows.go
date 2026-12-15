package localfolder

import (
	"errors"
	"fmt"

	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func fixedVolume(path string) bool {
	drive, err := windows.UTF16PtrFromString(filepath.VolumeName(path) + "\\")
	if err != nil {
		return false
	}
	t := windows.GetDriveType(drive)
	return t == windows.DRIVE_FIXED || t == windows.DRIVE_REMOVABLE
}

func Identity(path string) (string, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	h, err := windows.CreateFile(p, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)
	var info windows.ByHandleFileInformation
	if err = windows.GetFileInformationByHandle(h, &info); err != nil {
		return "", err
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
		return "", errors.New("不是普通目录")
	}
	return fmt.Sprintf("%x:%x:%x:%x", info.VolumeSerialNumber, info.FileIndexHigh, info.FileIndexLow, info.CreationTime.Nanoseconds()), nil
}

// Call the Windows Shell picker directly. The page can suggest a starting
// location, but only an item returned by the dialog can establish trust.
type shellItem struct{ methods *[8]uintptr }
type folderDialog struct{ methods *[24]uintptr }

const (
	release          = 2 // IUnknown
	show             = 3 // IModalWindow
	setOptions       = 9 // IFileDialog
	setFolder        = 12
	setTitle         = 17
	setOKButtonLabel = 18
	getResult        = 20
	getDisplayName   = 5 // IShellItem
)

func Pick(caption, button, hint string) (string, error) {
	failure := errors.New("无法打开文件夹选择器，请重新打开工作台")
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if e := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); e != nil && e != syscall.Errno(1) {
		return "", failure
	}
	defer windows.CoUninitialize()
	cls, _ := windows.GUIDFromString("{DC1C5A9C-E88A-4DDE-A5A1-60F82A20AEF7}")
	iid, _ := windows.GUIDFromString("{D57C7288-D4AD-4768-BE02-9D969532D960}")
	var dlg *folderDialog
	hr, _, _ := windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance").Call(uintptr(unsafe.Pointer(&cls)), 0, 1, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&dlg)))
	if int32(hr) < 0 || dlg == nil {
		return "", failure
	}
	self := uintptr(unsafe.Pointer(dlg))
	defer syscall.SyscallN(dlg.methods[release], self)
	// FOS_PICKFOLDERS | FORCEFILESYSTEM | PATHMUSTEXIST | NOCHANGEDIR | DONTADDTORECENT
	if hr, _, _ := syscall.SyscallN(dlg.methods[setOptions], self, 0x20|0x40|0x800|0x8|0x2000000); int32(hr) < 0 {
		return "", failure
	}
	title, e := windows.UTF16PtrFromString(caption)
	if e != nil {
		return "", failure
	}
	syscall.SyscallN(dlg.methods[setTitle], self, uintptr(unsafe.Pointer(title)))
	label, _ := windows.UTF16PtrFromString(button)
	syscall.SyscallN(dlg.methods[setOKButtonLabel], self, uintptr(unsafe.Pointer(label)))
	if Valid(hint) {
		var item *shellItem
		riid, _ := windows.GUIDFromString("{43826D1E-E718-42EE-BC55-A1E261C37BFE}")
		p, _ := windows.UTF16PtrFromString(hint)
		hr, _, _ = windows.NewLazySystemDLL("shell32.dll").NewProc("SHCreateItemFromParsingName").Call(uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(&riid)), uintptr(unsafe.Pointer(&item)))
		if int32(hr) >= 0 && item != nil {
			syscall.SyscallN(dlg.methods[setFolder], self, uintptr(unsafe.Pointer(item)))
			syscall.SyscallN(item.methods[release], uintptr(unsafe.Pointer(item)))
		}
	}
	hr, _, _ = syscall.SyscallN(dlg.methods[show], self, 0)
	if uint32(hr) == 0x800704c7 {
		return "", nil
	}
	if int32(hr) < 0 {
		return "", failure
	}
	var item *shellItem
	hr, _, _ = syscall.SyscallN(dlg.methods[getResult], self, uintptr(unsafe.Pointer(&item)))
	if int32(hr) < 0 || item == nil {
		return "", failure
	}
	defer syscall.SyscallN(item.methods[release], uintptr(unsafe.Pointer(item)))
	var path *uint16
	hr, _, _ = syscall.SyscallN(item.methods[getDisplayName], uintptr(unsafe.Pointer(item)), 0x80058000, uintptr(unsafe.Pointer(&path))) // SIGDN_FILESYSPATH
	if int32(hr) < 0 || path == nil {
		return "", failure
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(path))
	return windows.UTF16PtrToString(path), nil
}
