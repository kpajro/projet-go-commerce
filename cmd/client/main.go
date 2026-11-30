package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/pajro/pgo/internal/config"
	"github.com/pajro/pgo/internal/tui/client"
)

func main() {
	cfg := config.Load()

	program := tea.NewProgram(client.New(cfg.APIURL), tea.WithAltScreen())

	if _, err := program.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "erreur :", err)
		os.Exit(1)
	}
}
