package client

import (
	"github.com/charmbracelet/lipgloss"

	"github.com/pajro/pgo/internal/domain"
	"github.com/pajro/pgo/internal/tui/theme"
)

// Styles complète le thème partagé avec les styles propres au client.
// Toutes les couleurs viennent de internal/tui/theme : aucune n'est codée ici.
type Styles struct {
	Header   lipgloss.Style
	Selected lipgloss.Style
	Muted    lipgloss.Style
	Price    lipgloss.Style
	Total    lipgloss.Style
	ToastOK  lipgloss.Style
	ToastErr lipgloss.Style
	badge    lipgloss.Style
}

// NewStyles construit les styles du client.
func NewStyles() Styles {
	return Styles{
		Header:   lipgloss.NewStyle().Bold(true).Foreground(theme.Primary),
		Selected: lipgloss.NewStyle().Bold(true).Foreground(theme.Accent),
		Muted:    lipgloss.NewStyle().Foreground(theme.Muted),
		Price:    lipgloss.NewStyle().Foreground(theme.Success),
		Total:    lipgloss.NewStyle().Bold(true).Foreground(theme.Success),
		ToastOK:  lipgloss.NewStyle().Foreground(theme.Success).Bold(true),
		ToastErr: lipgloss.NewStyle().Foreground(theme.Danger).Bold(true),
		badge:    lipgloss.NewStyle().Padding(0, 1).Bold(true),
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
