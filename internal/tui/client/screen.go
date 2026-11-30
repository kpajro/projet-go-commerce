// Package client contient l'application TUI utilisateur (bubbletea).
//
// Architecture :
//   - App (app.go) est le modèle racine : il gère la taille du terminal, les
//     notifications (toasts), le spinner, l'en-tête et la barre d'aide.
//   - Chaque écran implémente Screen, dans son propre fichier.
//   - On change d'écran en renvoyant la commande navigate(nouvelEcran).
//   - Tout appel HTTP part dans une tea.Cmd (goroutine) et revient sous forme
//     de message : Update ne bloque jamais l'affichage.
package client

import (
	"context"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/pajro/pgo/internal/apiclient"
	"github.com/pajro/pgo/internal/domain"
	"github.com/pajro/pgo/internal/tui/theme"
)

// Screen est un écran de l'application.
type Screen interface {
	Init() tea.Cmd
	Update(msg tea.Msg) (Screen, tea.Cmd)
	View() string
	// Title s'affiche dans l'en-tête.
	Title() string
	// Keys alimente la barre d'aide (bubbles/help).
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
	// Busy affiche le spinner dans la barre d'état pendant un appel réseau.
	Busy bool
}

// LoggedIn indique si un utilisateur est connecté.
func (s *Session) LoggedIn() bool { return s.User != nil }

// Logout oublie le jeton et l'utilisateur.
func (s *Session) Logout() {
	s.API.SetToken("")
	s.User = nil
}

// requestTimeout borne chaque appel réseau lancé depuis l'interface.
const requestTimeout = 10 * time.Second

// call exécute fn dans une tea.Cmd avec un contexte borné et renvoie le
// message produit. C'est le seul endroit où l'interface touche au réseau.
func call(fn func(ctx context.Context) tea.Msg) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		return fn(ctx)
	}
}

// ---------- messages globaux, traités par App ----------

// navigateMsg remplace l'écran courant.
type navigateMsg struct{ screen Screen }

func navigate(s Screen) tea.Cmd { return func() tea.Msg { return navigateMsg{s} } }

// toastMsg affiche une notification temporaire.
type toastMsg struct {
	text  string
	isErr bool
}

func toast(text string) tea.Cmd { return func() tea.Msg { return toastMsg{text: text} } }

// errMsg transporte l'erreur d'un appel réseau. App l'affiche en toast et,
// si la session a expiré, renvoie vers l'écran de démarrage.
type errMsg struct{ err error }

func failed(err error) tea.Msg { return errMsg{err} }

type clearToastMsg struct{ id int }

// doneMsg conclut une action réussie. App l'exécute sur la goroutine de
// l'interface (jamais dans la tea.Cmd, pour éviter les accès concurrents à
// la Session) : apply modifie la session, puis toast s'affiche et next
// (s'il est défini) devient l'écran courant.
type doneMsg struct {
	apply func(*Session)
	toast string
	next  func(*Session) Screen
}

// ---------- raccourcis communs ----------

var (
	keyUp     = key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "haut"))
	keyDown   = key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "bas"))
	keyEnter  = key.NewBinding(key.WithKeys("enter"), key.WithHelp("entrée", "valider"))
	keyBack   = key.NewBinding(key.WithKeys("esc"), key.WithHelp("échap", "retour"))
	keyQuit   = key.NewBinding(key.WithKeys("q"), key.WithHelp("q", "quitter"))
	keyReload = key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "actualiser"))
)
