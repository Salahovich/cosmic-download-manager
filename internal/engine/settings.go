package engine

import (
	"cmp"
	"encoding/json"

	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

// UpdateSettings takes the settings that change, by their JSON names.
func (e *Engine) UpdateSettings(changes map[string]json.RawMessage) error {
	text, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	e.saving.Lock()
	defer e.saving.Unlock()
	e.mu.Lock()
	next := e.settings
	if err := json.Unmarshal(text, &next); err != nil {
		e.mu.Unlock()
		return err
	}
	next.Simultaneous = min(max(next.Simultaneous, 1), 50)
	next.Connections = clampConnections(next.Connections)
	next.Tries = min(max(next.Tries, 1), 100)
	next.SpeedLimit, next.UploadLimit = max(next.SpeedLimit, 0), max(next.UploadLimit, 0)
	_, modeGiven := changes["speedMode"]
	_, slowGiven := changes["slowSpeed"]
	_, moderateGiven := changes["moderateSpeed"]
	_, limitGiven := changes["speedLimit"]
	if limitGiven && !modeGiven && !slowGiven && !moderateGiven {
		if next.SpeedLimit == 0 {
			next.SpeedMode = model.SpeedUnlimited
		} else if next.SpeedMode == model.SpeedSlow {
			next.SlowSpeed = next.SpeedLimit
		} else {
			next.SpeedMode = model.SpeedModerate
			next.ModerateSpeed = next.SpeedLimit
		}
	}
	next.NormalizeSpeed()
	if err := proxyOf(next).Check(); err != nil {
		e.mu.Unlock()
		return err
	}
	otherProxy := proxyOf(next) != proxyOf(e.settings)
	connections := next.Connections != e.settings.Connections
	otherShare := next.Share != e.settings.Share
	e.settings, e.news.settings = next, true
	e.global.Set(next.SpeedLimit)
	e.torrents.LimitUpload(next.UploadLimit)
	if otherShare {
		e.reshare()
	}
	for id, j := range e.jobs {
		if d := e.find(id); connections && d != nil && j.transfer != nil {
			j.transfer.SetConnections(e.connections(d))
		}
	}
	e.schedule()
	e.nudge()
	e.mu.Unlock()
	if otherProxy {
		// Connections that wait for more work still go the old way.
		e.client.SetProxy(e.Proxy)
	}
	return e.store.SaveSettings(next)
}

func (e *Engine) connections(d *model.Download) int {
	return cmp.Or(d.Connections, e.settings.Connections)
}

func (e *Engine) limiter(d *model.Download) *fetch.Limiter {
	if d.SpeedLimit == nil {
		return e.global
	}
	return fetch.NewLimiter(*d.SpeedLimit)
}

func (e *Engine) Settings() model.Settings {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.settings
}
