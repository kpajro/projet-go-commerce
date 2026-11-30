package admin

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/lipgloss"

	"github.com/pajro/pgo/internal/domain"
	"github.com/pajro/pgo/internal/tui/theme"
)

// Styles complète le thème partagé. Toutes les couleurs viennent de theme.
type Styles struct {
	Header   lipgloss.Style
	Selected lipgloss.Style
	Muted    lipgloss.Style
	Total    lipgloss.Style
	ToastOK  lipgloss.Style
	ToastErr lipgloss.Style
	Stat     lipgloss.Style
	badge    lipgloss.Style
}

// NewStyles construit les styles de l'application admin.
func NewStyles() Styles {
	return Styles{
		Header:   lipgloss.NewStyle().Bold(true).Foreground(theme.Accent),
		Selected: lipgloss.NewStyle().Bold(true).Foreground(theme.Accent),
		Muted:    lipgloss.NewStyle().Foreground(theme.Muted),
		Total:    lipgloss.NewStyle().Bold(true).Foreground(theme.Success),
		ToastOK:  lipgloss.NewStyle().Foreground(theme.Success).Bold(true),
		ToastErr: lipgloss.NewStyle().Foreground(theme.Danger).Bold(true),
		Stat: lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(theme.Primary).
			Padding(0, 2).Align(lipgloss.Center),
		badge: lipgloss.NewStyle().Bold(true),
	}
}

// StatusBadge affiche un statut de commande avec sa couleur.
func (s Styles) StatusBadge(st domain.OrderStatus) string {
	color := theme.Muted
	switch st {
	case domain.StatusPending:
		color = theme.Warning
	case domain.StatusPaid:
		color = theme.Primary
	case domain.StatusShipped:
		color = theme.Accent
	case domain.StatusDelivered:
		color = theme.Success
	case domain.StatusCancelled:
		color = theme.Danger
	}
	return s.badge.Foreground(color).Render("● " + st.Label())
}

// newTable construit un tableau bubbles/table aux couleurs du thème.
func newTable(cols []table.Column, height int) table.Model {
	t := table.New(table.WithColumns(cols), table.WithFocused(true), table.WithHeight(max(4, height)))
	st := table.DefaultStyles()
	st.Header = st.Header.BorderStyle(lipgloss.NormalBorder()).BorderBottom(true).
		BorderForeground(theme.Muted).Bold(true)
	st.Selected = st.Selected.Foreground(theme.Accent).Bold(true)
	t.SetStyles(st)
	return t
}

// euro formate un montant : 1234.5 → « 1 234,50 € ».
func euro(v float64) string {
	s := strconv.FormatFloat(v, 'f', 2, 64)
	intPart, dec, _ := strings.Cut(s, ".")
	neg := strings.HasPrefix(intPart, "-")
	intPart = strings.TrimPrefix(intPart, "-")
	var b strings.Builder
	for i, r := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteRune(' ')
		}
		b.WriteRune(r)
	}
	out := b.String() + "," + dec + " €"
	if neg {
		out = "-" + out
	}
	return out
}

// truncate coupe s à n caractères visibles.
func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n <= 1 {
		return "…"
	}
	return string(r[:n-1]) + "…"
}
