package tui

import (
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type role int

const (
	roleText role = iota
	roleHighlight
	roleShine
)

type frame struct {
	content  []string
	colors   map[[2]int]role
	duration time.Duration
}

type model struct {
	frames []frame
	index  int
	done   bool
}

var bigLogo = []string{
	"██████╗ ██████╗ ██╗ ██████╗ ██╗  ██╗████████╗██████╗  ██████╗  ██████╗██╗  ██╗",
	"██╔══██╗██╔══██╗██║██╔════╝ ██║  ██║╚══██╔══╝██╔══██╗██╔═══██╗██╔════╝██║ ██╔╝",
	"██████╔╝██████╔╝██║██║  ███╗███████║   ██║   ██████╔╝██║   ██║██║     █████╔╝",
	"██╔══██╗██╔══██╗██║██║   ██║██╔══██║   ██║   ██╔══██╗██║   ██║██║     ██╔═██╗",
	"██████╔╝██║  ██║██║╚██████╔╝██║  ██║   ██║   ██║  ██║╚██████╔╝╚██████╗██║  ██╗",
	"╚═════╝ ╚═╝  ╚═╝╚═╝ ╚═════╝ ╚═╝  ╚═╝   ╚═╝   ╚═╝  ╚═╝ ╚═════╝  ╚═════╝╚═╝  ╚═╝",
}

var (
	styleText      = lipgloss.NewStyle().Foreground(lipgloss.Color("6"))
	styleHighlight = lipgloss.NewStyle().Foreground(lipgloss.Color("13")).Bold(true)
	styleShine     = lipgloss.NewStyle().Foreground(lipgloss.Color("15")).Bold(true)
)

func RunBanner() error {
	// Skip entirely in CI or dumb terminals, but allow rendering when NO_COLOR is set
	if os.Getenv("CI") != "" || os.Getenv("TERM") == "dumb" {
		return nil
	}

	// If NO_COLOR is present, fall back to non-colored styles so the ASCII
	// banner still appears (only color is suppressed).
	if os.Getenv("NO_COLOR") != "" {
		styleText = lipgloss.NewStyle()
		styleHighlight = lipgloss.NewStyle().Bold(true)
		styleShine = lipgloss.NewStyle().Bold(true)
	}

	m := model{
		frames: buildFrames(),
	}

	p := tea.NewProgram(m, tea.WithoutSignalHandler())
	_, err := p.Run()
	return err
}

func (m model) Init() tea.Cmd {
	return tickCmd(m.frames[0].duration)
}

func tickCmd(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg {
		return struct{}{}
	})
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg.(type) {
	case struct{}:
		// advance frames until we reach the last one; when the last frame's
		// duration elapses, quit so the caller can continue while the final
		// ASCII art remains on the terminal.
		if m.index < len(m.frames)-1 {
			m.index++
			return m, tickCmd(m.frames[m.index].duration)
		}
		return m, tea.Quit
	}
	return m, nil
}

func (m model) View() string {
	if len(m.frames) == 0 {
		return ""
	}

	return renderFrame(m.frames[m.index])
}

func renderFrame(f frame) string {
	var b strings.Builder

	for r, line := range f.content {
		for c, ch := range line {
			role, ok := f.colors[[2]int{r, c}]
			if !ok {
				role = roleText
			}

			switch role {
			case roleHighlight:
				b.WriteString(styleHighlight.Render(string(ch)))
			case roleShine:
				b.WriteString(styleShine.Render(string(ch)))
			default:
				b.WriteString(styleText.Render(string(ch)))
			}
		}
		b.WriteString("\n")
	}

	return b.String()
}

func buildFrames() []frame {
	var frames []frame

	// Slide-in mechanical (use rune counts so multi-byte glyphs align)
	maxWidth := len([]rune(bigLogo[0]))
	step := 6

	for progress := 0; progress <= maxWidth; progress += step {
		content := []string{}
		colors := map[[2]int]role{}

		for r, line := range bigLogo {
			runes := []rune(line)
			p := progress
			if p > len(runes) {
				p = len(runes)
			}
			visible := string(runes[:p])
			content = append(content, visible)

			for c := 0; c < p; c++ {
				colors[[2]int{r, c}] = roleText
			}
		}

		frames = append(frames, frame{
			content:  content,
			colors:   colors,
			duration: 55 * time.Millisecond,
		})
	}

	// Highlight I column (adjust index if needed)
	iColumn := 16

	for _, rl := range []role{roleHighlight, roleShine, roleHighlight} {
		colors := map[[2]int]role{}

		for row, line := range bigLogo {
			runes := []rune(line)
			if iColumn < len(runes) {
				colors[[2]int{row, iColumn}] = rl
			}
		}

		frames = append(frames, frame{
			content:  bigLogo,
			colors:   colors,
			duration: 80 * time.Millisecond,
		})
	}

	// Shimmer sweep (rune-aware)
	for offset := 0; offset < 8; offset++ {
		colors := map[[2]int]role{}

		for r, line := range bigLogo {
			runeLen := len([]rune(line))
			for c := 0; c < runeLen; c++ {
				if (c+offset)%12 == 0 {
					colors[[2]int{r, c}] = roleShine
				}
			}
		}

		frames = append(frames, frame{
			content:  bigLogo,
			colors:   colors,
			duration: 50 * time.Millisecond,
		})
	}

	// 100ms final pause
	frames = append(frames, frame{
		content:  bigLogo,
		duration: 100 * time.Millisecond,
	})

	return frames
}
