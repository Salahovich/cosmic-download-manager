package model

// What the computer can do when everything is done.
const (
	SleepWhenDone    = "sleep"
	ShutDownWhenDone = "shutdown"
	QuitWhenDone     = "quit"
)

type WhenDone struct {
	Action string `json:"action"`
	// At is when it happens, in milliseconds. It is only set in the last minute.
	At *int64 `json:"at,omitempty"`
}

type Settings struct {
	Folder       string `json:"folder"`
	SortByKind   bool   `json:"sortByKind"`
	Simultaneous int    `json:"simultaneous"`
	Connections  int    `json:"connections"`
	Tries        int    `json:"tries"`
	SpeedLimit   int64  `json:"speedLimit"`
	// SpeedMode is "slow", "moderate" or "unlimited".
	SpeedMode     string `json:"speedMode"`
	SlowSpeed     int64  `json:"slowSpeed"`
	ModerateSpeed int64  `json:"moderateSpeed"`
	// Theme is "system", "light" or "dark".
	Theme string `json:"theme"`
	// Palette is one of the coloured themes, see frontend/src/styles/themes.css.
	Palette string `json:"palette"`
	// Language is "system", "en" or "ar".
	Language string `json:"language"`
	Density  string `json:"density"`
	// Layout is "list" or "cards".
	Layout string `json:"layout"`
	// PartsView is how an opened download shows its parts: "blocks" or "line".
	PartsView string `json:"partsView"`
	// ShowSpeed puts the total speed above the list.
	ShowSpeed bool `json:"showSpeed"`
	// NarrowSidebar leaves only the icons of the sidebar.
	NarrowSidebar bool `json:"narrowSidebar"`
	// ClosedSections are the closed parts of the list, such as "failed finished".
	ClosedSections     string `json:"closedSections"`
	StartWithSystem    bool   `json:"startWithSystem"`
	OfferCopiedLinks   bool   `json:"offerCopiedLinks"`
	NotifyWhenFinished bool   `json:"notifyWhenFinished"`
	NotifyWhenFailed   bool   `json:"notifyWhenFailed"`
	// VideoQuality is chosen until the person picks another one.
	VideoQuality string `json:"videoQuality"`
	// SignIn is where the person is signed in to video sites: empty for nowhere,
	// "firefox", or the path of a cookies.txt file.
	SignIn string `json:"signIn"`
	// AskBrowserLinks opens the window for each link from a browser. Otherwise files start at once.
	AskBrowserLinks bool `json:"askBrowserLinks"`
	// SmallWindow shows a download from a browser in a window of its own instead of the whole app.
	SmallWindow bool `json:"smallWindow"`
	// Agents is what happens when an AI agent wants a download: "ask" the person, "start" it, or "off".
	Agents string `json:"agents"`
	// AgentsSeeAll shows agents all downloads, and not only those that agents asked for.
	AgentsSeeAll bool `json:"agentsSeeAll"`
	// KeepAwake stops the computer from going to sleep while something is downloading.
	KeepAwake bool `json:"keepAwake"`
	// Proxy is "system", "none", or "own" for the one in the next three.
	Proxy         string `json:"proxy"`
	ProxyAddress  string `json:"proxyAddress"`
	ProxyUser     string `json:"proxyUser"`
	ProxyPassword string `json:"proxyPassword"`
	// UploadLimit is for all torrents together, in bytes per second. 0 means no limit.
	UploadLimit int64 `json:"uploadLimit"`
	// Share is how long a finished torrent is given to others: "even" until they got as
	// much as the person did, "always" until it is stopped, or "never".
	Share string `json:"share"`
	// KnowsTorrents is true once the person has read how torrents work.
	KnowsTorrents bool `json:"knowsTorrents"`
	// AutoUpdate looks for a newer Cosmic from time to time.
	AutoUpdate bool `json:"autoUpdate"`
	// SecurityCheck looks for threats in each finished file.
	SecurityCheck bool `json:"securityCheck"`
}

func DefaultSettings(folder string) Settings {
	return Settings{
		Folder:             folder,
		Simultaneous:       3,
		Tries:              5,
		SpeedMode:          SpeedUnlimited,
		SlowSpeed:          DefaultSlowSpeed,
		ModerateSpeed:      DefaultModerateSpeed,
		Theme:              "system",
		Palette:            "cosmic",
		Language:           "system",
		Density:            "comfortable",
		Layout:             "list",
		PartsView:          "blocks",
		ShowSpeed:          true,
		OfferCopiedLinks:   true,
		NotifyWhenFinished: true,
		NotifyWhenFailed:   true,
		VideoQuality:       "1080",
		AskBrowserLinks:    true,
		SmallWindow:        true,
		Agents:             AskForAgents,
		KeepAwake:          true,
		Proxy:              "system",
		Share:              ShareEven,
		AutoUpdate:         true,
		SecurityCheck:      true,
	}
}

const (
	AskForAgents   = "ask"
	StartForAgents = "start"
	AgentsOff      = "off"
)

const (
	ShareEven   = "even"
	ShareAlways = "always"
	ShareNever  = "never"
)

const (
	SpeedSlow      = "slow"
	SpeedModerate  = "moderate"
	SpeedUnlimited = "unlimited"

	DefaultSlowSpeed     int64 = 1 << 20
	DefaultModerateSpeed int64 = 5 << 20
	MinModeSpeed         int64 = 10 << 10
)

// EffectiveSpeedLimit returns the active global cap in bytes per second.
func (s Settings) EffectiveSpeedLimit() int64 {
	switch s.SpeedMode {
	case SpeedSlow:
		return s.SlowSpeed
	case SpeedModerate:
		return s.ModerateSpeed
	default:
		return 0
	}
}

// NormalizeSpeed keeps speed modes valid and synchronizes SpeedLimit with the active mode.
func (s *Settings) NormalizeSpeed() {
	if s.SlowSpeed <= 0 {
		s.SlowSpeed = DefaultSlowSpeed
	} else if s.SlowSpeed < MinModeSpeed {
		s.SlowSpeed = MinModeSpeed
	}
	if s.ModerateSpeed <= 0 {
		s.ModerateSpeed = DefaultModerateSpeed
	} else if s.ModerateSpeed < MinModeSpeed {
		s.ModerateSpeed = MinModeSpeed
	}
	switch s.SpeedMode {
	case SpeedSlow, SpeedModerate, SpeedUnlimited:
	default:
		s.SpeedMode = SpeedUnlimited
	}
	s.SpeedLimit = s.EffectiveSpeedLimit()
}
