package assoc

import (
	"errors"
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	fileID = "Cosmic.Torrent"
	linkID = "Cosmic.Magnet"
	name   = "Cosmic"
)

// software is where the settings of programs are. Only tests change it.
var software = `Software`

func classes(path string) string { return software + `\Classes\` + path }

var (
	shlwapi     = windows.NewLazySystemDLL("shlwapi.dll")
	query       = shlwapi.NewProc("AssocQueryStringW")
	shell32     = windows.NewLazySystemDLL("shell32.dll")
	notify      = shell32.NewProc("SHChangeNotify")
	assocChange = uintptr(0x08000000)
)

// Now asks Windows who opens what.
func Now() Status {
	return Status{On: read(classes(fileID+`\shell\open\command`), "") != "", Files: opens(".torrent"), Links: opens("magnet")}
}

func opens(what string) bool {
	program, err := os.Executable()
	if err != nil {
		return false
	}
	const executable = 2
	text, _ := windows.UTF16PtrFromString(what)
	verb, _ := windows.UTF16PtrFromString("open")
	found := make([]uint16, 1024)
	size := uint32(len(found))
	result, _, _ := query.Call(0, executable, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(&found[0])), uintptr(unsafe.Pointer(&size)))
	return result == 0 && strings.EqualFold(windows.UTF16ToString(found), program)
}

// Set offers Cosmic to Windows, or takes that back. The flag is for the start
// from Windows. Programs that the person uses for this now keep it, until the
// person chooses Cosmic in the settings of Windows.
func Set(on bool, flag string) error {
	defer notify.Call(assocChange, 0, 0, 0)
	if !on {
		return remove()
	}
	program, err := os.Executable()
	if err != nil {
		return err
	}
	return write(program, flag)
}

// Refresh follows Cosmic when it was moved to another folder.
func Refresh(flag string) error {
	parts := strings.Split(read(classes(fileID+`\shell\open\command`), ""), `"`)
	if len(parts) < 2 {
		return nil
	}
	// A second copy of Cosmic does not take it away from the first.
	if _, err := os.Stat(parts[1]); err == nil {
		return nil
	}
	program, err := os.Executable()
	if err != nil {
		return err
	}
	return write(program, flag)
}

func command(program, flag string) string { return `"` + program + `" ` + flag + ` "%1"` }

func write(program, flag string) error {
	run := command(program, flag)
	icon := `"` + program + `",0`
	values := []struct{ path, name, value string }{
		{classes(fileID), "", "Torrent"},
		{classes(fileID + `\DefaultIcon`), "", icon},
		{classes(fileID + `\shell\open\command`), "", run},
		{classes(linkID), "", "URL:Magnet link"},
		{classes(linkID), "URL Protocol", ""},
		{classes(linkID + `\DefaultIcon`), "", icon},
		{classes(linkID + `\shell\open\command`), "", run},
		{classes(`.torrent\OpenWithProgids`), fileID, ""},
		{software + `\Cosmic\Capabilities`, "ApplicationName", name},
		{software + `\Cosmic\Capabilities`, "ApplicationDescription", "Download manager"},
		{software + `\Cosmic\Capabilities\FileAssociations`, ".torrent", fileID},
		{software + `\Cosmic\Capabilities\UrlAssociations`, "magnet", linkID},
		{software + `\RegisteredApplications`, name, software + `\Cosmic\Capabilities`},
	}
	// What belongs to another program stays.
	if owner := read(classes(".torrent"), ""); owner == "" {
		values = append(values, struct{ path, name, value string }{classes(".torrent"), "", fileID})
	}
	if owner := read(classes(`magnet\shell\open\command`), ""); owner == "" || ours(owner) {
		values = append(values,
			struct{ path, name, value string }{classes("magnet"), "", "URL:Magnet link"},
			struct{ path, name, value string }{classes("magnet"), "URL Protocol", ""},
			struct{ path, name, value string }{classes(`magnet\shell\open\command`), "", run})
	}
	for _, v := range values {
		key, _, err := registry.CreateKey(registry.CURRENT_USER, v.path, registry.SET_VALUE)
		if err != nil {
			return err
		}
		if err := errors.Join(key.SetStringValue(v.name, v.value), key.Close()); err != nil {
			return err
		}
	}
	return nil
}

// ours tells whether a command is the one that was written for Cosmic.
func ours(run string) bool {
	return run != "" && run == read(classes(linkID+`\shell\open\command`), "")
}

func remove() error {
	mine := ours(read(classes(`magnet\shell\open\command`), ""))
	problem := errors.Join(
		forget(classes(`.torrent\OpenWithProgids`), fileID),
		forget(software+`\RegisteredApplications`, name),
		removeKeys(software+`\Cosmic\Capabilities`, "FileAssociations", "UrlAssociations", ""),
	)
	if read(classes(".torrent"), "") == fileID {
		problem = errors.Join(problem, forget(classes(".torrent"), ""))
	}
	inside := []string{`shell\open\command`, `shell\open`, `shell`, `DefaultIcon`, ""}
	if mine {
		problem = errors.Join(problem, removeKeys(classes("magnet"), inside...))
	}
	return errors.Join(problem, removeKeys(classes(fileID), inside...), removeKeys(classes(linkID), inside...))
}

func removeKeys(path string, inside ...string) error {
	var problem error
	for _, part := range inside {
		full := path
		if part != "" {
			full += `\` + part
		}
		if err := registry.DeleteKey(registry.CURRENT_USER, full); err != nil && !errors.Is(err, registry.ErrNotExist) {
			problem = errors.Join(problem, err)
		}
	}
	return problem
}

func forget(path, value string) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer key.Close()
	if err := key.DeleteValue(value); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

func read(path, value string) string {
	key, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer key.Close()
	text, _, err := key.GetStringValue(value)
	if err != nil {
		return ""
	}
	return text
}

// Choose opens the page of Windows where the person picks a program.
func Choose() error {
	page, err := windows.UTF16PtrFromString("ms-settings:defaultapps?registeredAppUser=" + name)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, nil, page, nil, nil, windows.SW_SHOWNORMAL)
}
