package ui

import (
	"fmt"
	"strconv"
	"strings"

	"gomu/internal/config"

	tea "github.com/charmbracelet/bubbletea"
)

func (m *Model) runCommand(value string) (tea.Model, tea.Cmd) {
	parts := strings.Fields(value)
	if len(parts) == 0 {
		return m, nil
	}
	switch strings.ToLower(parts[0]) {
	case "/help":
		m.showHelp()
		return m, nil
	case "/clear":
		m.output.Clear()
		m.refreshOutput(true)
		return m, nil
	case "/quit":
		m.Close()
		return m, tea.Quit
	case "/disconnect":
		if m.connectCancel != nil {
			m.connectCancel()
			m.connectCancel = nil
		}
		if m.session != nil {
			m.session.Close()
			m.session = nil
		}
		m.connectionID++
		m.state = disconnected
		m.status = "disconnected"
		m.appendLocal(localStyle.Render("Disconnected."), true)
		return m, nil
	case "/reconnect":
		if !m.hasWorld {
			m.appendLocal(errorStyle.Render("No world selected. Use /connect <domain> [port] [--ssl]."), true)
			return m, nil
		}
		m.appendLocal(localStyle.Render("Reconnecting to "+m.world.Address()+"..."), true)
		return m, m.connectWorld(m.world)
	case "/connect":
		world, err := m.connectionFromCommand(parts)
		if err != nil {
			m.appendLocal(errorStyle.Render(err.Error()), true)
			return m, nil
		}
		m.appendLocal(localStyle.Render("Connecting to "+world.Address()+tlsLabel(world)+"..."), true)
		return m, m.connect(world)
	case "/world", "/worlds":
		selector := strings.TrimSpace(value[len(parts[0]):])
		if selector == "" {
			m.showWorlds()
			return m, nil
		}
		for _, world := range m.worlds {
			if strings.EqualFold(world.DisplayName(), selector) {
				m.appendLocal(localStyle.Render("Selecting "+world.DisplayName()+"..."), true)
				return m, m.connectWorld(world)
			}
		}
		m.appendLocal(errorStyle.Render(fmt.Sprintf("World %q not found. Use /world to list configured worlds.", selector)), true)
		return m, nil
	case "/character", "/characters":
		selector := strings.TrimSpace(value[len(parts[0]):])
		if selector == "" {
			m.showCharacters()
			return m, nil
		}
		if !m.hasWorld {
			m.appendLocal(errorStyle.Render("Select a world before selecting a character."), true)
			return m, nil
		}
		for _, character := range m.world.Characters {
			if strings.EqualFold(character.Name, selector) {
				unchanged := m.world.Character.Name == character.Name
				m.world.Character = character
				for index := range m.worlds {
					if strings.EqualFold(m.worlds[index].DisplayName(), m.world.DisplayName()) {
						m.worlds[index].Character = character
					}
				}
				m.status = "selected character " + character.Name
				m.appendLocal(localStyle.Render("Selected character "+character.Name+"."), true)
				if m.world.AutoLogin && !(unchanged && m.state == connected) {
					m.appendLocal(localStyle.Render("Connecting as "+character.Name+"..."), true)
					return m, m.connect(m.world)
				}
				return m, nil
			}
		}
		m.appendLocal(errorStyle.Render(fmt.Sprintf("Character %q not found. Use /character to list configured characters.", selector)), true)
		return m, nil
	default:
		m.appendLocal(errorStyle.Render("Unknown local command "+parts[0]+". Use /help, or prefix text with // to send a leading slash."), true)
		return m, nil
	}
}

func (m *Model) connectionFromCommand(parts []string) (config.World, error) {
	if len(parts) == 1 {
		if m.hasWorld {
			return m.world, nil
		}
		return config.World{}, fmt.Errorf("usage: /connect <domain> [port] [--ssl]")
	}
	world := config.World{Domain: parts[1], Port: config.DefaultPort}
	portSet := false
	for _, argument := range parts[2:] {
		switch argument {
		case "--ssl", "ssl":
			world.SSL = true
		default:
			if portSet {
				return config.World{}, fmt.Errorf("usage: /connect <domain> [port] [--ssl]")
			}
			port, err := strconv.Atoi(argument)
			if err != nil || port < 1 || port > 65535 {
				return config.World{}, fmt.Errorf("invalid port %q: expected a number from 1 to 65535", argument)
			}
			world.Port = port
			portSet = true
		}
	}
	world.Name = world.Address()
	return world, nil
}

func (m *Model) showWorlds() {
	if len(m.worlds) == 0 {
		m.appendLocal(localStyle.Render("No saved worlds. Use /connect <domain> [port] [--ssl]."), true)
		return
	}
	var text strings.Builder
	text.WriteString("Configured worlds:")
	for _, world := range m.worlds {
		marker := "  "
		if m.hasWorld && strings.EqualFold(world.DisplayName(), m.world.DisplayName()) {
			marker = "* "
		}
		fmt.Fprintf(&text, "\n%s%-20s %s%s", marker, world.DisplayName(), world.Address(), tlsLabel(world))
	}
	m.appendLocal(localStyle.Render(text.String()), true)
}

func (m *Model) showCharacters() {
	if !m.hasWorld {
		m.appendLocal(localStyle.Render("No world selected."), true)
		return
	}
	if len(m.world.Characters) == 0 {
		m.appendLocal(localStyle.Render("No configured characters for "+m.world.DisplayName()+"."), true)
		return
	}
	var text strings.Builder
	text.WriteString("Characters for " + m.world.DisplayName() + ":")
	for _, character := range m.world.Characters {
		marker := "  "
		if m.world.Character.Name == character.Name {
			marker = "* "
		}
		fmt.Fprintf(&text, "\n%s%s", marker, character.Name)
	}
	m.appendLocal(localStyle.Render(text.String()), true)
}

func (m *Model) showHelp() {
	help := `Local commands:
  /connect <domain> [port] [--ssl]  Connect to a server (default port 4000)
  /disconnect                      Close the current connection
  /reconnect                       Reconnect to the selected world
  /world [name]                    List or select configured worlds
  /character [name]                List or select characters for this world
  /clear                           Clear scrollback
  /quit                            Exit gomu
  //text                           Send text beginning with a slash

Keys:
  Enter       Send a command       Up/Down      Browse command history
  PgUp/PgDn   Scroll output        Mouse wheel  Scroll output
  Ctrl+L      Clear scrollback     F1           Show this help
  Ctrl+C      Quit`
	m.appendLocal(localStyle.Render(help), true)
}
