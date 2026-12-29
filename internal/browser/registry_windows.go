package browser

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func keyOf(browser, host string) string { return browser + `\NativeMessagingHosts\` + host }

func registered(browser, host string) string {
	return defaultValue(registry.CURRENT_USER, keyOf(browser, host))
}

func register(browser, host, manifest string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, keyOf(browser, host), registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	return key.SetStringValue("", manifest)
}

func unregister(browser, host string) error {
	err := registry.DeleteKey(registry.CURRENT_USER, keyOf(browser, host))
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}

func defaultValue(root registry.Key, path string) string {
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer key.Close()
	value, _, _ := key.GetStringValue("")
	return value
}

// installed returns where a browser is on this computer, or an empty text.
func installed(k known) string {
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		found := []string{defaultValue(root, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\`+k.program)}
		// Browsers also tell Windows about themselves here, to become the default one.
		const clients = `SOFTWARE\Clients\StartMenuInternet`
		if key, err := registry.OpenKey(root, clients, registry.ENUMERATE_SUB_KEYS); err == nil {
			names, _ := key.ReadSubKeyNames(-1)
			_ = key.Close()
			for _, name := range names {
				found = append(found, defaultValue(root, clients+`\`+name+`\shell\open\command`))
			}
		}
		for _, command := range found {
			// Some name a small program next to the browser, which starts it.
			path := filepath.Join(filepath.Dir(programIn(command)), k.program)
			if !k.is(path) {
				continue
			}
			if _, err := os.Stat(path); err == nil {
				return path
			}
		}
	}
	return ""
}

// programIn returns the path at the start of a command, which can be in quotes.
func programIn(command string) string {
	if rest, quoted := strings.CutPrefix(command, `"`); quoted {
		path, _, _ := strings.Cut(rest, `"`)
		return path
	}
	return command
}

// ancestors returns the programs that this one was started by, the nearest first.
// Some browsers have a command window in between.
func ancestors() []string {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snapshot)
	parents := map[uint32]uint32{}
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		parents[entry.ProcessID] = entry.ParentProcessID
	}
	var paths []string
	id := windows.GetCurrentProcessId()
	for range 4 {
		if id = parents[id]; id == 0 {
			break
		}
		if path := pathOf(id); path != "" {
			paths = append(paths, path)
		}
	}
	return paths
}

func pathOf(process uint32) string {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, process)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(handle)
	text := make([]uint16, windows.MAX_LONG_PATH)
	length := uint32(len(text))
	if windows.QueryFullProcessImageName(handle, 0, &text[0], &length) != nil {
		return ""
	}
	return windows.UTF16ToString(text[:length])
}
