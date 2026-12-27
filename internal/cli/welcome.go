package cli

import (
	"io"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"golang.org/x/term"
)

// welcomePalette is the animated accent the intro banner cycles through. It is
// a short warm-to-cool ramp, so the border and wordmark gently shimmer instead
// of blinking.
var welcomePalette = []lipgloss.Color{
	"205", "207", "213", "177", "141", "105", "99", "63",
}

// welcomeTickMsg drives one animation frame.
type welcomeTickMsg struct{}

// welcomeModel renders a short, self-terminating intro: a bordered card whose
// accent colour advances each frame, then it quits (or quits at once on a
// keypress) so the plain help text follows underneath.
type welcomeModel struct {
	version string
	frame   int
	frames  int
}

func (m welcomeModel) Init() tea.Cmd { return welcomeTick() }

func welcomeTick() tea.Cmd {
	return tea.Tick(80*time.Millisecond, func(time.Time) tea.Msg { return welcomeTickMsg{} })
}

func (m welcomeModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg.(type) {
	case tea.KeyMsg:
		return m, tea.Quit
	case welcomeTickMsg:
		m.frame++
		if m.frame >= m.frames {
			return m, tea.Quit
		}
		return m, welcomeTick()
	}
	return m, nil
}

func (m welcomeModel) View() string {
	accent := welcomePalette[m.frame%len(welcomePalette)]
	title := lipgloss.NewStyle().Bold(true).Foreground(accent).Render("C T X F O R G E")
	tag := lipgloss.NewStyle().Foreground(lipgloss.Color("245")).Render("reverse-engineering context for AI coding agents")
	hints := lipgloss.NewStyle().Foreground(lipgloss.Color("250")).Render("init · setup · analyze · rag · serve · mcp")
	ver := lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Render("v" + m.version)
	body := strings.Join([]string{title, "", tag, "", hints, ver}, "\n")
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(accent).
		Padding(1, 4).
		Align(lipgloss.Center).
		Render(body) + "\n"
}

// showWelcome plays the intro animation on an interactive terminal and reports
// whether it ran. A non-terminal writer (a pipe, a file, a test buffer) is left
// untouched, so scripting and tests keep the plain help output unchanged. Input
// is read from the terminal only when it actually is one; otherwise an empty
// reader keeps the animation non-blocking until it finishes on its own.
func showWelcome(out io.Writer, in io.Reader, version string) bool {
	outFile, ok := out.(*os.File)
	if !ok || !term.IsTerminal(int(outFile.Fd())) {
		return false
	}
	var inReader io.Reader = strings.NewReader("")
	if inFile, ok := in.(*os.File); ok && term.IsTerminal(int(inFile.Fd())) {
		inReader = in
	}
	program := tea.NewProgram(
		welcomeModel{version: version, frames: 18},
		tea.WithOutput(out),
		tea.WithInput(inReader),
	)
	if _, err := program.Run(); err != nil {
		return false
	}
	return true
}
