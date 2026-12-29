package disk

import (
	"os"

	"golang.org/x/sys/windows"
)

const (
	otherDrive = windows.ERROR_NOT_SAME_DEVICE
	inUse      = windows.ERROR_SHARING_VIOLATION
)

// makeSparse stops Windows from filling everything before a far write with zeros.
func makeSparse(file *os.File) error {
	var returned uint32
	return windows.DeviceIoControl(windows.Handle(file.Fd()), windows.FSCTL_SET_SPARSE, nil, 0, nil, 0, &returned, nil)
}

func freeSpace(folder string) (int64, error) {
	path, err := windows.UTF16PtrFromString(folder)
	if err != nil {
		return 0, err
	}
	var free uint64
	err = windows.GetDiskFreeSpaceEx(path, &free, nil, nil)
	return int64(free), err
}

// MarkFromInternet lets SmartScreen and Office treat the file as they treat a
// browser download. Drives without NTFS cannot keep the mark.
func MarkFromInternet(path string) {
	_ = os.WriteFile(path+":Zone.Identifier", []byte("[ZoneTransfer]\r\nZoneId=3\r\n"), 0o644)
}

// DownloadsFolder is where the person keeps downloads, also after moving it.
func DownloadsFolder() (string, error) {
	return windows.KnownFolderPath(windows.FOLDERID_Downloads, windows.KF_FLAG_DEFAULT)
}
