package network

import (
	"net/url"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	iphlpapi          = windows.NewLazySystemDLL("iphlpapi.dll")
	connectivityHint  = iphlpapi.NewProc("GetNetworkConnectivityHint")
	winhttp           = windows.NewLazySystemDLL("winhttp.dll")
	currentUserConfig = winhttp.NewProc("WinHttpGetIEProxyConfigForCurrentUser")
	openSession       = winhttp.NewProc("WinHttpOpen")
	proxyForURL       = winhttp.NewProc("WinHttpGetProxyForUrl")
	globalFree        = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalFree")
)

// Offline tells whether Windows knows that there is no internet. It says false
// when it is not sure, and in versions of Windows before 2004.
func Offline() bool {
	var hint struct {
		level, cost                int32
		approaching, over, roaming byte
	}
	const none, localAccess = 1, 2
	if connectivityHint.Find() != nil {
		return false
	}
	if failed, _, _ := connectivityHint.Call(uintptr(unsafe.Pointer(&hint))); failed != 0 {
		return false
	}
	return hint.level == none || hint.level == localAccess
}

// The settings of Windows are read again after this time.
const (
	configFor = 10 * time.Second
	answerFor = 5 * time.Minute
)

type config struct{ script, proxy, bypass string }

type answer struct {
	link *url.URL
	at   time.Time
}

var system struct {
	sync.Mutex
	read    time.Time
	config  config
	session uintptr
	// answers of the script, by scheme and host.
	answers map[string]answer
}

// ofSystem asks for what is set in the settings of Windows. It does not search
// the network for a script, because that is slow and anybody in the network
// could answer.
func ofSystem(link *url.URL) *url.URL {
	system.Lock()
	defer system.Unlock()
	if time.Since(system.read) > configFor {
		next := readConfig()
		if next != system.config || system.answers == nil {
			system.answers = map[string]answer{}
		}
		system.config, system.read = next, time.Now()
	}
	if system.config.script != "" {
		key := link.Scheme + "://" + link.Host
		known, ok := system.answers[key]
		if !ok || time.Since(known.at) > answerFor {
			known = answer{askScript(system.config.script, key+"/", link.Scheme), time.Now()}
			system.answers[key] = known
		}
		return known.link
	}
	if system.config.proxy == "" || bypassed(link.Hostname(), system.config.bypass) {
		return nil
	}
	return choose(system.config.proxy, link.Scheme)
}

func readConfig() config {
	var raw struct {
		autoDetect            int32
		script, proxy, bypass *uint16
	}
	if ok, _, _ := currentUserConfig.Call(uintptr(unsafe.Pointer(&raw))); ok == 0 {
		return config{}
	}
	return config{take(raw.script), take(raw.proxy), take(raw.bypass)}
}

func askScript(script, link, scheme string) *url.URL {
	if system.session == 0 {
		const noProxy = 1
		system.session, _, _ = openSession.Call(0, noProxy, 0, 0, 0)
		if system.session == 0 {
			return nil
		}
	}
	where, err1 := windows.UTF16PtrFromString(script)
	what, err2 := windows.UTF16PtrFromString(link)
	if err1 != nil || err2 != nil {
		return nil
	}
	const configURL = 2
	options := struct {
		flags, detect uint32
		script        *uint16
		reserved      uintptr
		reserved2     uint32
		logon         int32
	}{flags: configURL, script: where, logon: 1}
	var found struct {
		access        uint32
		proxy, bypass *uint16
	}
	if ok, _, _ := proxyForURL.Call(system.session, uintptr(unsafe.Pointer(what)), uintptr(unsafe.Pointer(&options)), uintptr(unsafe.Pointer(&found))); ok == 0 {
		return nil
	}
	proxy := take(found.proxy)
	take(found.bypass)
	return choose(proxy, scheme)
}

// take copies a text of Windows and gives its memory back.
func take(text *uint16) string {
	if text == nil {
		return ""
	}
	defer globalFree.Call(uintptr(unsafe.Pointer(text)))
	return windows.UTF16PtrToString(text)
}
