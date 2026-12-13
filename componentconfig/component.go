// Package componentconfig is the schema of the process config files the
// control plane edits on an edge through COMPONENT_CONFIG
// (client/component_config.proto): which keys exist, their types, which are
// credentials, which the box owns, and the rules a value must meet.
//
// Both sides run this code: the control plane validates a value before it
// stores or sends it, the agent validates it again before it touches the
// file, and then hands the whole file to the component's own `check-config`
// (the strict loader the component itself starts with), which has the last
// word.
package componentconfig

import client "github.com/CloudNativeWorks/elchi-proto/client"

// Component names a process whose config file is edited.
type Component string

const (
	Agent     Component = "elchi-client"
	Shield    Component = "elchi-shield"
	AIGateway Component = "elchi-ai-gateway"
)

// Components lists every component, in display order.
func Components() []Component { return []Component{Shield, AIGateway, Agent} }

// File is the component's process config file.
func (c Component) File() string {
	switch c {
	case Agent:
		return "/etc/elchi/config.yaml"
	case Shield:
		return "/etc/elchi/elchi-shield/config.yaml"
	case AIGateway:
		return "/etc/elchi/elchi-ai-gateway/config.yaml"
	}
	return ""
}

// Unit is the component's systemd unit.
func (c Component) Unit() string {
	switch c {
	case Agent, Shield, AIGateway:
		return string(c) + ".service"
	}
	return ""
}

// Valid reports whether c is a known component.
func (c Component) Valid() bool { return c.File() != "" }

// Proto is c as the wire enum.
func (c Component) Proto() client.ConfigComponent {
	switch c {
	case Agent:
		return client.ConfigComponent_CONFIG_COMPONENT_AGENT
	case Shield:
		return client.ConfigComponent_CONFIG_COMPONENT_SHIELD
	case AIGateway:
		return client.ConfigComponent_CONFIG_COMPONENT_AI_GATEWAY
	}
	return client.ConfigComponent_CONFIG_COMPONENT_UNSPECIFIED
}

// FromProto is the component a wire enum names ("" for none).
func FromProto(p client.ConfigComponent) Component {
	switch p {
	case client.ConfigComponent_CONFIG_COMPONENT_AGENT:
		return Agent
	case client.ConfigComponent_CONFIG_COMPONENT_SHIELD:
		return Shield
	case client.ConfigComponent_CONFIG_COMPONENT_AI_GATEWAY:
		return AIGateway
	}
	return ""
}
