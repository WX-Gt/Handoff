// Package wire contains the constrained messages exchanged with a member device.
package wire

import "handoff.local/demo/internal/agentcli"

type Profile struct {
	Skills       string
	Availability string
	Capacity     int
}
type Request struct {
	Action, ID, Lease, Device, Stage, Output string
	Failed                                   bool
	Agents                                   map[string]agentcli.Check
	Profile                                  *Profile
}
type Job struct {
	ID, Title, Criteria, Agent, Mode, Owner, State, Creator string
}
type Reply struct {
	Error, Token, Member, Project, Prompt, Agent, Lease, State string
	Jobs                                                       []Job
}
