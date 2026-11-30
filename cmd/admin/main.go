package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/pajro/pgo/internal/config"
	"github.com/pajro/pgo/internal/tui/admin"
)

func main() {
	cfg := config.Load()

	program := tea.NewProgram(admin.New(cfg.APIURL), tea.WithAltScreen())

	if _, err := program.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "erreur :", err)
		os.Exit(1)
	}
}
