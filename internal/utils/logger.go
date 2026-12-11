package utils

import (
	"fmt"
	"io"
	"os"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/term"
)

type Logger struct {
	name   string
	out    output
	errOut output
}

type output struct {
	writer  io.Writer
	colored bool
}

func NewLogger(name string, out, errOut io.Writer) *Logger {
	return &Logger{
		name:   name,
		out:    colorWriter(out),
		errOut: colorWriter(errOut),
	}
}

func colorWriter(out io.Writer) output {
	if f, ok := out.(*os.File); ok && term.IsTerminal(f.Fd()) && os.Getenv("NO_COLOR") == "" {
		lipgloss.EnableLegacyWindowsANSI(f)
		w := colorprofile.NewWriter(out, os.Environ())
		if w.Profile >= colorprofile.ANSI {
			return output{writer: w, colored: true}
		}
	}
	return output{writer: out}
}

func (l *Logger) Infof(format string, args ...any) error {
	return l.print(l.out, "INFO", "4", format, args...)
}

func (l *Logger) Successf(format string, args ...any) error {
	return l.print(l.out, "SUCCESS", "2", format, args...)
}

func (l *Logger) Warnf(format string, args ...any) error {
	return l.print(l.errOut, "WARN", "3", format, args...)
}

func (l *Logger) Errorf(format string, args ...any) error {
	return l.print(l.errOut, "ERROR", "1", format, args...)
}

func (l *Logger) print(out output, level, color, format string, args ...any) error {
	if out.colored {
		level = lipgloss.NewStyle().Foreground(lipgloss.Color(color)).Render(level)
	}
	_, err := fmt.Fprintf(out.writer, "%s [%s] %s\n", level, l.name, fmt.Sprintf(format, args...))
	return err
}
