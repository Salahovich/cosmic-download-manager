//go:build !windows

package app

import "github.com/wailsapp/wails/v3/pkg/application"

func openFile(path string) error { return application.Get().Browser.OpenFile(path) }
