package core

func init() {
	RegisterEvent[AgentPicked]("AgentPicked")
}

// LastAgent is the agent and model the user last started a session on.
type LastAgent struct {
	Provider string `json:"provider"`
	Model    string `json:"model,omitempty"`
}

// AgentPicked is the agent and model a session was started on by the user, or the last one restored.
type AgentPicked struct {
	LastAgent
}

func (e AgentPicked) Scope() SessionID { return "" }

func (e AgentPicked) Apply(s *State) error {
	s.LastAgent = e.LastAgent
	return nil
}
