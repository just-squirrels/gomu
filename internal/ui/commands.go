package ui

import (
	"fmt"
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
			m.appendLocal(errorStyle.Render("No world selected. Use /connect <host> [--ssl]."), true)
			return m, nil
		}
		m.appendLocal(localStyle.Render("Reconnecting to "+m.world.Address()+"..."), true)
		return m, m.connect(m.world)
	case "/reload":
		m.reloadConfig()
		return m, nil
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
				return m, m.connect(world)
			}
		}
		m.appendLocal(errorStyle.Render(fmt.Sprintf("World %q not found. Use /world to list configured worlds.", selector)), true)
		return m, nil
	default:
		m.appendLocal(errorStyle.Render("Unknown local command "+parts[0]+". Use /help, or prefix text with // to send a leading slash."), true)
		return m, nil
	}
}

func (m *Model) reloadConfig() {
	if m.configPath == "" {
		m.appendLocal(errorStyle.Render("No configuration file loaded."), true)
		return
	}
	selector := ""
	name := ""
	if m.hasWorld {
		for _, world := range m.worlds {
			if strings.EqualFold(world.DisplayName(), m.world.DisplayName()) {
				selector = world.DisplayName()
				name = m.world.Character.Name
				break
			}
		}
	}
	loaded, selected, err := config.Resolve(config.Options{
		ConfigPath: m.configPath, Selector: selector, Name: name,
	})
	if err != nil {
		m.appendLocal(errorStyle.Render("Reload failed: "+err.Error()), true)
		return
	}
	m.worlds = loaded.Worlds
	m.globalHighlights = loaded.Highlights
	m.highlights = newHighlighter(loaded.Highlights)
	if selected != nil {
		m.world = *selected
		m.highlights = newHighlighter(m.world.Highlights)
	} else if m.hasWorld {
		m.world.Highlights = loaded.Highlights
	}
	m.appendLocal(successStyle.Render("Configuration reloaded."), true)
}

func (m *Model) connectionFromCommand(parts []string) (config.World, error) {
	if len(parts) == 1 {
		if m.hasWorld {
			return m.world, nil
		}
		return config.World{}, fmt.Errorf("usage: /connect <host> [--ssl]")
	}
	world := config.World{Host: parts[1]}
	for _, argument := range parts[2:] {
		switch argument {
		case "--ssl", "ssl":
			world.SSL = true
		default:
			return config.World{}, fmt.Errorf("usage: /connect <host> [--ssl]")
		}
	}
	host, err := config.NormalizeHost(world.Host)
	if err != nil {
		return config.World{}, err
	}
	world.Host = host
	world.Name = world.Address()
	return world, nil
}

func (m *Model) showWorlds() {
	if len(m.worlds) == 0 {
		m.appendLocal(localStyle.Render("No saved worlds. Use /connect <host> [--ssl]."), true)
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

func (m *Model) showHelp() {
	help := `Local commands:
  /connect <host> [--ssl]              Connect to a server using domain:port
  /disconnect                      Close the current connection
  /reconnect                       Reconnect to the selected world
  /reload                          Reload the configuration file
  /world [name]                    List or select configured worlds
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
