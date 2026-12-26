package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gomu/internal/config"
	"gomu/internal/session"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type connectionState int

const (
	disconnected connectionState = iota
	connecting
	connected
)

func (s connectionState) String() string {
	switch s {
	case connecting:
		return "connecting"
	case connected:
		return "connected"
	default:
		return "disconnected"
	}
}

type connectedMsg struct {
	id      int
	world   config.World
	session *session.Session
	err     error
}

type sessionEventMsg struct {
	id    int
	event session.Event
}

type Model struct {
	ctx      context.Context
	worlds   []config.World
	world    config.World
	hasWorld bool
	timeout  time.Duration

	viewport viewport.Model
	input    textinput.Model
	spinner  spinner.Model
	output   outputBuffer

	state         connectionState
	session       *session.Session
	connectionID  int
	connectCancel context.CancelFunc
	status        string

	width  int
	height int
	ready  bool

	history      []string
	historyIndex int
	draft        string
}

func New(ctx context.Context, worlds []config.World, selected *config.World, timeout time.Duration) *Model {
	input := textinput.New()
	input.Prompt = "› "
	input.Placeholder = "Type a command, or /help for local commands"
	input.CharLimit = 4096
	input.PromptStyle = promptStyle
	input.PlaceholderStyle = placeholderStyle
	input.Focus()

	spin := spinner.New()
	spin.Spinner = spinner.Dot
	spin.Style = connectingStyle

	model := &Model{
		ctx: ctx, worlds: worlds, timeout: timeout,
		viewport: viewport.New(80, 18), input: input, spinner: spin,
		state: disconnected, status: "not connected", historyIndex: 0,
	}
	if selected != nil {
		model.world = *selected
		model.hasWorld = true
	}
	model.output.WriteLocal(localStyle.Render("Welcome to gomu."))
	if model.hasWorld && model.world.NeedsCharacter() {
		model.output.WriteLocal(localStyle.Render("Choose a character for " + model.world.DisplayName() + " with /character <name>:"))
		for _, character := range model.world.Characters {
			model.output.WriteLocal(localStyle.Render("  " + character.Name))
		}
	} else if model.hasWorld {
		model.output.WriteLocal(localStyle.Render(fmt.Sprintf("Connecting to %s (%s).", model.world.DisplayName(), model.world.Address())))
	} else if len(model.worlds) > 0 {
		model.output.WriteLocal(localStyle.Render("Choose a configured world with /world <name>:"))
		for _, world := range model.worlds {
			model.output.WriteLocal(localStyle.Render(fmt.Sprintf("  %-20s %s%s", world.DisplayName(), world.Address(), tlsLabel(world))))
		}
	} else {
		model.output.WriteLocal(localStyle.Render("Use /connect <domain> [port] [--ssl] to connect, or /help for help."))
	}
	return model
}

func (m *Model) Init() tea.Cmd {
	commands := []tea.Cmd{textinput.Blink}
	if m.hasWorld && !m.world.NeedsCharacter() {
		commands = append(commands, m.connect(m.world))
	}
	return tea.Batch(commands...)
}

func (m *Model) Close() {
	if m.connectCancel != nil {
		m.connectCancel()
	}
	if m.session != nil {
		m.session.Close()
	}
}

func (m *Model) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch message := message.(type) {
	case tea.WindowSizeMsg:
		m.width = message.Width
		m.height = message.Height
		m.ready = true
		m.resize()
		return m, nil
	case tea.KeyMsg:
		return m.handleKey(message)
	case connectedMsg:
		return m.handleConnected(message)
	case sessionEventMsg:
		return m.handleSessionEvent(message)
	case spinner.TickMsg:
		if m.state == connecting {
			var command tea.Cmd
			m.spinner, command = m.spinner.Update(message)
			return m, command
		}
		return m, nil
	}

	var inputCommand, viewportCommand tea.Cmd
	m.input, inputCommand = m.input.Update(message)
	m.viewport, viewportCommand = m.viewport.Update(message)
	return m, tea.Batch(inputCommand, viewportCommand)
}

func (m *Model) handleKey(message tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch message.Type {
	case tea.KeyCtrlC:
		m.Close()
		return m, tea.Quit
	case tea.KeyCtrlL:
		m.output.Clear()
		m.refreshOutput(true)
		return m, nil
	case tea.KeyF1:
		m.showHelp()
		return m, nil
	case tea.KeyPgUp, tea.KeyPgDown:
		var command tea.Cmd
		m.viewport, command = m.viewport.Update(message)
		return m, command
	case tea.KeyUp:
		m.previousHistory()
		return m, nil
	case tea.KeyDown:
		m.nextHistory()
		return m, nil
	case tea.KeyEnter:
		value := strings.TrimSpace(m.input.Value())
		if value == "" {
			return m, nil
		}
		m.addHistory(value)
		m.input.Reset()
		if strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "//") {
			return m.runCommand(value)
		}
		value = strings.TrimPrefix(value, "//")
		m.send(value)
		return m, nil
	}

	var command tea.Cmd
	m.input, command = m.input.Update(message)
	return m, command
}

func (m *Model) handleConnected(message connectedMsg) (tea.Model, tea.Cmd) {
	if message.id != m.connectionID {
		if message.session != nil {
			message.session.Close()
		}
		return m, nil
	}
	if m.connectCancel != nil {
		m.connectCancel()
		m.connectCancel = nil
	}
	if message.err != nil {
		m.state = disconnected
		m.status = "connection failed"
		m.appendLocal(errorStyle.Render(message.err.Error()), true)
		return m, nil
	}

	m.session = message.session
	m.world = message.world
	m.hasWorld = true
	m.state = connected
	m.status = "connected to " + message.world.Address()
	m.appendLocal(successStyle.Render("Connected to "+message.world.Address()+"."), true)
	if message.world.AutoLogin && message.world.Character.Name != "" {
		if err := m.session.Send(message.world.Character.Name); err != nil {
			m.appendLocal(errorStyle.Render("Automatic login failed: "+err.Error()), true)
		} else if err := m.session.Send(message.world.Character.Password); err != nil {
			m.appendLocal(errorStyle.Render("Automatic login failed: "+err.Error()), true)
		} else {
			m.appendLocal(localStyle.Render("Automatic login sent for "+message.world.Character.Name+"."), true)
		}
	}
	return m, waitForSession(message.id, message.session)
}

func (m *Model) handleSessionEvent(message sessionEventMsg) (tea.Model, tea.Cmd) {
	if message.id != m.connectionID {
		return m, nil
	}
	switch message.event.Kind {
	case session.DataEvent:
		m.appendServer(message.event.Data)
		return m, waitForSession(message.id, m.session)
	case session.DisconnectedEvent:
		if m.session != nil {
			m.session.Close()
		}
		m.session = nil
		m.state = disconnected
		m.status = "disconnected"
		if message.event.Err != nil {
			m.status = "connection lost"
			m.appendLocal(errorStyle.Render("Disconnected: "+message.event.Err.Error()), true)
		} else {
			m.appendLocal(localStyle.Render("Disconnected."), true)
		}
	}
	return m, nil
}

func (m *Model) connect(world config.World) tea.Cmd {
	if m.connectCancel != nil {
		m.connectCancel()
	}
	if m.session != nil {
		m.session.Close()
		m.session = nil
	}
	m.connectionID++
	m.world = world
	m.hasWorld = true
	m.state = connecting
	m.status = "dialing " + world.Address()
	ctx, cancel := context.WithTimeout(m.ctx, m.timeout)
	m.connectCancel = cancel
	return tea.Batch(dial(ctx, m.connectionID, world), m.spinner.Tick)
}

func (m *Model) connectWorld(world config.World) tea.Cmd {
	if !world.NeedsCharacter() {
		return m.connect(world)
	}
	if m.connectCancel != nil {
		m.connectCancel()
		m.connectCancel = nil
	}
	if m.session != nil {
		m.session.Close()
		m.session = nil
	}
	m.connectionID++
	m.world = world
	m.hasWorld = true
	m.state = disconnected
	m.status = "select a character"
	m.appendLocal(localStyle.Render("Choose a character for "+world.DisplayName()+" with /character <name>:"), true)
	m.showCharacters()
	return nil
}

func dial(ctx context.Context, id int, world config.World) tea.Cmd {
	return func() tea.Msg {
		connection, err := session.Dial(ctx, world)
		return connectedMsg{id: id, world: world, session: connection, err: err}
	}
}

func waitForSession(id int, connection *session.Session) tea.Cmd {
	if connection == nil {
		return nil
	}
	events := connection.Events()
	return func() tea.Msg {
		event, ok := <-events
		if !ok {
			event = session.Event{Kind: session.DisconnectedEvent}
		}
		return sessionEventMsg{id: id, event: event}
	}
}

func (m *Model) send(line string) {
	if m.state != connected || m.session == nil {
		m.appendLocal(errorStyle.Render("Not connected. Use /connect or /reconnect first."), true)
		return
	}
	if err := m.session.Send(line); err != nil {
		m.status = "send failed"
		m.appendLocal(errorStyle.Render(err.Error()), true)
	}
}

func (m *Model) addHistory(value string) {
	if len(m.history) == 0 || m.history[len(m.history)-1] != value {
		m.history = append(m.history, value)
		if len(m.history) > 500 {
			m.history = m.history[len(m.history)-500:]
		}
	}
	m.historyIndex = len(m.history)
	m.draft = ""
}

func (m *Model) previousHistory() {
	if len(m.history) == 0 {
		return
	}
	if m.historyIndex == len(m.history) {
		m.draft = m.input.Value()
	}
	if m.historyIndex > 0 {
		m.historyIndex--
	}
	m.input.SetValue(m.history[m.historyIndex])
	m.input.CursorEnd()
}

func (m *Model) nextHistory() {
	if m.historyIndex >= len(m.history) {
		return
	}
	m.historyIndex++
	if m.historyIndex == len(m.history) {
		m.input.SetValue(m.draft)
	} else {
		m.input.SetValue(m.history[m.historyIndex])
	}
	m.input.CursorEnd()
}

func (m *Model) appendServer(data []byte) {
	follow := !m.ready || m.viewport.AtBottom()
	m.output.WriteServer(data)
	m.refreshOutput(follow)
}

func (m *Model) appendLocal(text string, follow bool) {
	m.output.WriteLocal(text)
	m.refreshOutput(follow)
}

func (m *Model) refreshOutput(follow bool) {
	width := max(1, m.viewport.Width)
	m.viewport.SetContent(ansi.Wrap(m.output.String(), width, ""))
	if follow {
		m.viewport.GotoBottom()
	}
}

func (m *Model) resize() {
	bodyHeight := max(1, m.height-5)
	m.viewport.Width = max(1, m.width-2)
	m.viewport.Height = bodyHeight
	m.input.Width = max(1, m.width-8)
	m.refreshOutput(true)
}

func (m *Model) View() string {
	if !m.ready {
		return "Starting gomu..."
	}
	worldName := "no world"
	if m.hasWorld {
		worldName = m.world.DisplayName()
		if m.world.Character.Name != "" {
			worldName += " · " + m.world.Character.Name
		}
	}
	left := titleStyle.Render(" GOMU ") + " " + worldStyle.Render(worldName)
	stateText := m.state.String()
	if m.state == connecting {
		stateText = m.spinner.View() + " " + stateText
	}
	right := m.stateStyle().Render(stateText)
	header := headerStyle.Render(fitColumns(left, right, max(1, m.width-2)))

	body := bodyStyle.Render(m.viewport.View())
	inputBox := m.inputStyle().Width(max(0, m.width-4)).Render(m.input.View())

	footerLeft := m.status
	if !m.viewport.AtBottom() {
		footerLeft = fmt.Sprintf("%s | scroll %.0f%%", footerLeft, m.viewport.ScrollPercent()*100)
	}
	footerRight := "↑/↓ history  PgUp/PgDn scroll  F1 help  Ctrl+C quit"
	footer := footerStyle.Render(fitColumns(mutedStyle.Render(footerLeft), mutedStyle.Render(footerRight), max(1, m.width-2)))
	return lipgloss.JoinVertical(lipgloss.Left, header, body, inputBox, footer)
}

func (m *Model) stateStyle() lipgloss.Style {
	switch m.state {
	case connecting:
		return connectingStyle
	case connected:
		return successStyle
	default:
		return disconnectedStyle
	}
}

func (m *Model) inputStyle() lipgloss.Style {
	style := inputStyle
	if m.state == connected {
		style = style.BorderForeground(colorGreen)
	} else if m.state == connecting {
		style = style.BorderForeground(colorYellow)
	}
	return style
}

func fitColumns(left, right string, width int) string {
	if width <= 0 {
		return ""
	}
	leftWidth := lipgloss.Width(left)
	rightWidth := lipgloss.Width(right)
	if leftWidth+rightWidth+1 > width {
		available := max(0, width-rightWidth-1)
		left = ansi.Truncate(left, available, "…")
		leftWidth = lipgloss.Width(left)
	}
	padding := max(1, width-leftWidth-rightWidth)
	return ansi.Truncate(left+strings.Repeat(" ", padding)+right, width, "")
}

func tlsLabel(world config.World) string {
	if world.SSL {
		return " (TLS)"
	}
	return ""
}
