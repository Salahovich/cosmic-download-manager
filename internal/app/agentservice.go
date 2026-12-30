package app

import (
	"log"

	"github.com/Salahovich/cosmic-download-manager/internal/agent"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

// AgentsState is what the settings page shows about AI agents.
type AgentsState struct {
	// Apps are those on this computer that can use Cosmic.
	Apps     []agent.App `json:"apps"`
	Activity []Activity  `json:"activity"`
	// Program and Arguments are for any other app.
	Program   string   `json:"program"`
	Arguments []string `json:"arguments"`
}

// ListenToAgents answers AI agents. The folder is where their door is.
func ListenToAgents(s *Service, folder string) {
	listener, err := agent.Listen(folder, s.agents.answer)
	if err != nil {
		log.Println("could not listen to agents:", err)
		return
	}
	s.agentListener = listener
}

// newAgents connects them to the windows.
func (s *Service) newAgents() *agents {
	return &agents{
		engine:  s.engine,
		changed: func() { application.Get().Event.Emit("agents", nil) },
		ask: func(links []BrowserLink) {
			if len(links) == 1 {
				s.askAbout(links[0], s.show)
				return
			}
			s.stage(links, s.show)
		},
		takeBack: s.takeBack,
		started: func(by string, entries []model.NewDownload) {
			options := notifications.NotificationOptions{ID: "agent", Title: s.say(by + " started a download"), Body: entries[0].Name}
			if len(entries) > 1 {
				options.Title = s.say(by + " started " + count(len(entries), "download"))
			}
			s.notify(options)
		},
		open: func(id string) {
			s.show()
			if id != "" {
				application.Get().Event.Emit("reveal", id)
			}
		},
	}
}

// takeBack closes the small window with a question of an agent.
func (s *Service) takeBack(question string) {
	s.mu.Lock()
	keys := []string{}
	for key, w := range s.smalls {
		if w.download == "" && w.link.Asked != nil && w.link.Asked.Question == question {
			keys = append(keys, key)
		}
	}
	s.mu.Unlock()
	for _, key := range keys {
		go s.closeSmall(key)
	}
}

// decline tells the agent that the person closed the window without a download.
func (s *Service) decline(link BrowserLink) {
	if link.Asked != nil {
		s.agents.questions.end(link.Asked.Question, agent.Declined)
	}
}

// Declined is called when the person is done with links from agents. Those that were downloaded do not count.
func (s *Service) Declined(questions []string) {
	for _, id := range questions {
		s.agents.questions.end(id, agent.Declined)
	}
}

func (s *Service) Agents() AgentsState {
	return AgentsState{Apps: s.agentApps.List(), Activity: s.agents.lately(), Program: s.agentApps.Program(), Arguments: agent.Arguments("")}
}

func (s *Service) SetUpAgent(id string) error { return s.agentApps.SetUp(id) }

func (s *Service) DisconnectAgent(id string) error {
	return s.agentApps.Disconnect(id)
}
