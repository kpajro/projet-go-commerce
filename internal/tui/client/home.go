package client

import (
	"context"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
)

// homeEntry est une entrée du menu d'accueil. Chaque fonctionnalité ajoute
// la sienne avec registerHomeEntry dans son propre fichier (fonction init),
// sans modifier home.go.
type homeEntry struct {
	order int    // position dans le menu
	label string // libellé affiché
	// visible décide si l'entrée s'affiche (ex. seulement une fois connecté).
	visible func(s *Session) bool
	// open construit l'écran ouvert par l'entrée.
	open func(s *Session) (Screen, tea.Cmd)
}

var homeEntries []homeEntry

func registerHomeEntry(e homeEntry) {
	homeEntries = append(homeEntries, e)
	sort.SliceStable(homeEntries, func(i, j int) bool { return homeEntries[i].order < homeEntries[j].order })
}

func loggedIn(s *Session) bool  { return s.LoggedIn() }
func loggedOut(s *Session) bool { return !s.LoggedIn() }

// homeScreen est le menu principal ; il affiche aussi l'état du serveur.
type homeScreen struct {
	sess    *Session
	cursor  int
	server  string // "", "ok" ou message d'erreur
	version string
}

type healthMsg struct {
	status, version string
	err             error
}

func newHomeScreen(s *Session) *homeScreen { return &homeScreen{sess: s} }

func (h *homeScreen) Title() string { return " · Accueil" }

func (h *homeScreen) Init() tea.Cmd {
	return call(func(ctx context.Context) tea.Msg {
		status, err := h.sess.API.Health(ctx)
		if err != nil {
			return healthMsg{err: err}
		}
		v, _ := h.sess.API.Version(ctx)
		return healthMsg{status: status, version: v}
	})
}

// entries renvoie les entrées visibles, plus « Quitter » en dernier.
func (h *homeScreen) entries() []homeEntry {
	var out []homeEntry
	for _, e := range homeEntries {
		if e.visible == nil || e.visible(h.sess) {
			out = append(out, e)
		}
	}
	return append(out, homeEntry{label: "Quitter"})
}

func (h *homeScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case healthMsg:
		if msg.err != nil {
			h.server = errorText(msg.err)
		} else {
			h.server, h.version = msg.status, msg.version
		}
	case tea.KeyMsg:
		entries := h.entries()
		switch {
		case key.Matches(msg, keyUp):
			h.cursor = (h.cursor - 1 + len(entries)) % len(entries)
		case key.Matches(msg, keyDown):
			h.cursor = (h.cursor + 1) % len(entries)
		case key.Matches(msg, keyReload):
			h.server = ""
			return h, h.Init()
		case key.Matches(msg, keyQuit):
			return h, tea.Quit
		case key.Matches(msg, keyEnter):
			e := entries[min(h.cursor, len(entries)-1)]
			if e.open == nil {
				return h, tea.Quit
			}
			next, cmd := e.open(h.sess)
			if next == nil {
				// L'entrée a agi sans changer d'écran (ex. déconnexion).
				h.cursor = 0
				return h, cmd
			}
			return h, tea.Batch(cmd, navigate(next))
		}
	}
	return h, nil
}

func (h *homeScreen) View() string {
	st := h.sess.Styles
	var b strings.Builder

	switch h.server {
	case "":
		b.WriteString(st.Muted.Render("Connexion au serveur…"))
	case "ok":
		b.WriteString(h.sess.Theme.Success.Render("● Serveur opérationnel"))
		if h.version != "" {
			b.WriteString(st.Muted.Render("  (API v" + h.version + ")"))
		}
	default:
		b.WriteString(h.sess.Theme.Error.Render("● " + h.server))
	}
	b.WriteString("\n\n")

	if h.sess.LoggedIn() {
		b.WriteString("Bonjour " + st.Selected.Render(h.sess.User.Email) + " !\n\n")
	} else {
		b.WriteString("Bienvenue sur la boutique E-Go.\n\n")
	}

	for i, e := range h.entries() {
		if i == h.cursor {
			b.WriteString(st.Selected.Render("▸ "+e.label) + "\n")
		} else {
			b.WriteString("  " + e.label + "\n")
		}
	}
	return h.sess.Theme.Box.Render(b.String())
}

func (h *homeScreen) Keys() []key.Binding {
	return []key.Binding{keyUp, keyDown, keyEnter, keyReload, keyQuit}
}
