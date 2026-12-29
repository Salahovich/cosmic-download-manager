package browser

import (
	"bytes"
	"encoding/binary"

	"golang.org/x/sys/windows"
)

var (
	kernel32     = windows.NewLazySystemDLL("kernel32.dll")
	enumNames    = kernel32.NewProc("EnumResourceNamesW")
	findResource = kernel32.NewProc("FindResourceW")
)

// iconOf returns the largest picture of the icon of a program as a data address, or an empty text.
func iconOf(program string) string {
	module, err := windows.LoadLibraryEx(program, 0, windows.LOAD_LIBRARY_AS_DATAFILE|windows.LOAD_LIBRARY_AS_IMAGE_RESOURCE)
	if err != nil {
		return ""
	}
	defer windows.FreeLibrary(module)
	var group windows.Handle
	// Windows shows the first icon of a program, too.
	_, _, _ = enumNames.Call(uintptr(module), uintptr(windows.RT_GROUP_ICON), windows.NewCallback(func(_, _, name, _ uintptr) uintptr {
		found, _, _ := findResource.Call(uintptr(module), name, uintptr(windows.RT_GROUP_ICON))
		group = windows.Handle(found)
		return 0
	}), 0)
	if group == 0 {
		return ""
	}
	list, err := windows.LoadResourceData(module, group)
	if err != nil {
		return ""
	}
	// A header of 6 bytes, then 14 for each size. The last two are the number of its picture.
	const header, line = 6, 14
	var best []byte
	for at := header; at+line <= len(list); at += line {
		id := windows.ResourceID(binary.LittleEndian.Uint16(list[at+12:]))
		info, err := windows.FindResource(module, id, windows.RT_ICON)
		if err != nil {
			continue
		}
		picture, err := windows.LoadResourceData(module, info)
		// The large ones are PNG.
		if err == nil && bytes.HasPrefix(picture, []byte("\x89PNG")) && len(picture) > len(best) {
			best = picture
		}
	}
	return crop(best)
}
