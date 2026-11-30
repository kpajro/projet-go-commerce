package admin

import (
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
)

// homeEntry est une entrée du menu d'administration. Chaque écran ajoute la
// sienne avec registerHomeEntry (fonction init de son fichier).
type homeEntry struct {
	order int
	label string
	open  func(s *Session) Screen
}

var homeEntries []homeEntry

func registerHomeEntry(e homeEntry) {
	homeEntries = append(homeEntries, e)
	sort.SliceStable(homeEntries, func(i, j int) bool { return homeEntries[i].order < homeEntries[j].order })
}

// dashboardPanel est le point d'extension du tableau de bord : il renvoie la
// commande de chargement et le rendu des indicateurs (voir stats.go).
var dashboardPanel func(s *Session) (load tea.Cmd, update func(tea.Msg) bool, view func() string)

// homeScreen est le tableau de bord : indicateurs + menu.
type homeScreen struct {
	sess   *Session
	cursor int

	loadPanel   tea.Cmd
	updatePanel func(tea.Msg) bool
	viewPanel   func() string
}

func newHomeScreen(s *Session) *homeScreen {
	h := &homeScreen{sess: s}
	if dashboardPanel != nil {
		h.loadPanel, h.updatePanel, h.viewPanel = dashboardPanel(s)
	}
	return h
}

func (h *homeScreen) Title() string { return " · Tableau de bord" }

func (h *homeScreen) Init() tea.Cmd { return h.loadPanel }

func (h *homeScreen) entries() []homeEntry {
	return append(append([]homeEntry{}, homeEntries...),
		homeEntry{label: "Se déconnecter", open: func(s *Session) Screen {
			s.Logout()
			return newLoginScreen(s)
		}},
		homeEntry{label: "Quitter"},
	)
}

func (h *homeScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	if h.updatePanel != nil && h.updatePanel(msg) {
		return h, nil
	}
	km, ok := msg.(tea.KeyMsg)
	if !ok {
		return h, nil
	}
	entries := h.entries()
	switch {
	case key.Matches(km, keyUp):
		h.cursor = (h.cursor - 1 + len(entries)) % len(entries)
	case key.Matches(km, keyDown):
		h.cursor = (h.cursor + 1) % len(entries)
	case key.Matches(km, keyReload):
		return h, h.loadPanel
	case key.Matches(km, keyQuit):
		return h, tea.Quit
	case key.Matches(km, keyEnter):
		e := entries[min(h.cursor, len(entries)-1)]
		if e.open == nil {
			return h, tea.Quit
		}
		return h, navigate(e.open(h.sess))
	}
	return h, nil
}

func (h *homeScreen) View() string {
	st := h.sess.Styles
	var b strings.Builder
	if h.viewPanel != nil {
		b.WriteString(h.viewPanel() + "\n\n")
	}
	var menu strings.Builder
	for i, e := range h.entries() {
		if i == h.cursor {
			menu.WriteString(st.Selected.Render("▸ "+e.label) + "\n")
		} else {
			menu.WriteString("  " + e.label + "\n")
		}
	}
	b.WriteString(h.sess.Theme.Box.Render(strings.TrimRight(menu.String(), "\n")))
	return b.String()
}

func (h *homeScreen) Keys() []key.Binding {
	return []key.Binding{keyUp, keyDown, keyEnter, keyReload, keyQuit}
}
