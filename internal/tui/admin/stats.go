package admin

import (
	"context"
	"strconv"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/pajro/pgo/internal/domain"
)

type statsMsg struct{ stats domain.Stats }

// Le tableau de bord affiche les indicateurs clés au-dessus du menu.
func init() {
	dashboardPanel = func(s *Session) (tea.Cmd, func(tea.Msg) bool, func() string) {
		var stats *domain.Stats

		load := call(func(ctx context.Context) tea.Msg {
			st, err := s.API.AdminStats(ctx)
			if err != nil {
				return failed(err)
			}
			return statsMsg{st}
		})

		update := func(msg tea.Msg) bool {
			if m, ok := msg.(statsMsg); ok {
				st := m.stats
				stats = &st
				return true
			}
			return false
		}

		view := func() string {
			if stats == nil {
				return s.Styles.Muted.Render("Chargement des indicateurs…")
			}
			card := func(label, value string) string {
				return s.Styles.Stat.Render(s.Styles.Total.Render(value) + "\n" + s.Styles.Muted.Render(label))
			}
			top := lipgloss.JoinHorizontal(lipgloss.Top,
				card("chiffre d'affaires TTC", euro(stats.Revenue)),
				card("commandes", strconv.Itoa(stats.Orders)),
				card("clients", strconv.Itoa(stats.Clients)),
				card("produits", strconv.Itoa(stats.Products)),
			)
			var statuses []string
			for _, st := range domain.AllStatuses {
				statuses = append(statuses, s.Styles.StatusBadge(st)+" "+strconv.Itoa(stats.ByStatus[st]))
			}
			return top + "\n" + lipgloss.JoinHorizontal(lipgloss.Top, joinWithSpaces(statuses)...)
		}
		return load, update, view
	}
}

func joinWithSpaces(parts []string) []string {
	out := make([]string, 0, len(parts)*2)
	for i, p := range parts {
		if i > 0 {
			out = append(out, "   ")
		}
		out = append(out, p)
	}
	return out
}
