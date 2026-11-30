// Package admin contient l'application TUI administrateur (bubbletea).
//
// Même architecture que l'application client :
//   - App (app.go) est le modèle racine (en-tête, notifications, spinner, aide) ;
//   - chaque écran implémente Screen dans son propre fichier ;
//   - navigate(écran) change d'écran ;
//   - tout appel HTTP passe par call() et revient sous forme de message.
package admin

import (
	"context"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/pajro/pgo/internal/apiclient"
	"github.com/pajro/pgo/internal/domain"
	"github.com/pajro/pgo/internal/tui/theme"
)

// Screen est un écran de l'application admin.
type Screen interface {
	Init() tea.Cmd
	Update(msg tea.Msg) (Screen, tea.Cmd)
	View() string
	Title() string
	Keys() []key.Binding
}

// Session est l'état partagé par tous les écrans.
type Session struct {
	API    *apiclient.Client
	Theme  theme.Theme
	Styles Styles
	User   *domain.User
	Width  int
	Height int
	Busy   bool
}

// LoggedIn indique si un administrateur est connecté.
func (s *Session) LoggedIn() bool { return s.User != nil }

// Logout oublie le jeton et l'utilisateur.
func (s *Session) Logout() {
	s.API.SetToken("")
	s.User = nil
}

const requestTimeout = 10 * time.Second

// call exécute fn dans une tea.Cmd avec un contexte borné.
func call(fn func(ctx context.Context) tea.Msg) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		return fn(ctx)
	}
}

type navigateMsg struct{ screen Screen }

func navigate(s Screen) tea.Cmd { return func() tea.Msg { return navigateMsg{s} } }

type toastMsg struct {
	text  string
	isErr bool
}

func toast(text string) tea.Cmd { return func() tea.Msg { return toastMsg{text: text} } }

type errMsg struct{ err error }

func failed(err error) tea.Msg { return errMsg{err} }

type clearToastMsg struct{ id int }

// doneMsg conclut une action réussie : apply modifie la session (sur la
// goroutine de l'interface), puis toast s'affiche et next devient l'écran courant.
type doneMsg struct {
	apply func(*Session)
	toast string
	next  func(*Session) Screen
}

var (
	keyUp     = key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "haut"))
	keyDown   = key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "bas"))
	keyEnter  = key.NewBinding(key.WithKeys("enter"), key.WithHelp("entrée", "ouvrir"))
	keyBack   = key.NewBinding(key.WithKeys("esc"), key.WithHelp("échap", "retour"))
	keyQuit   = key.NewBinding(key.WithKeys("q"), key.WithHelp("q", "quitter"))
	keyReload = key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "actualiser"))
	keyNew    = key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "créer"))
	keyEdit   = key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "modifier"))
	keyDelete = key.NewBinding(key.WithKeys("d", "delete"), key.WithHelp("d", "supprimer"))
)
