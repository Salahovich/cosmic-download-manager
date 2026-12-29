package browser

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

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

// installed tells whether a program is on this computer, and returns its icon.
func installed(program string) (icon string, found bool) {
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		path := strings.Trim(defaultValue(root, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\`+program), `"`)
		if path == "" {
			continue
		}
		if _, err := os.Stat(path); err == nil {
			return logoIn(filepath.Dir(path)), true
		}
	}
	return "", false
}

// logoIn finds the picture that a browser brings for the Start menu.
func logoIn(folder string) string {
	for _, pattern := range []string{`*\VisualElements\Logo.png`, `browser\VisualElements\VisualElements_150.png`} {
		paths, _ := filepath.Glob(filepath.Join(folder, pattern))
		for _, path := range paths {
			if image, err := os.ReadFile(path); err == nil && len(image) < 1<<18 {
				return crop(image)
			}
		}
	}
	return ""
}
