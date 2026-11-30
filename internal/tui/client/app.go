package client

import (
	"errors"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/pajro/pgo/internal/apiclient"
	"github.com/pajro/pgo/internal/domain"
	"github.com/pajro/pgo/internal/tui/theme"
)

// toastDuration est la durée d'affichage d'une notification.
const toastDuration = 4 * time.Second

// App est le modèle racine de l'application client.
type App struct {
	sess   *Session
	screen Screen
	spin   spinner.Model
	help   help.Model

	toast   string
	toastKO bool
	toastID int
}

// New construit l'application pour l'API située à apiURL.
func New(apiURL string) *App {
	return newApp(apiclient.New(apiURL), nil)
}

// NewLoggedIn démarre directement connecté (utilisé par le serveur SSH, qui
// a déjà authentifié l'utilisateur).
func NewLoggedIn(apiURL, token string, user domain.User) *App {
	api := apiclient.New(apiURL)
	api.SetToken(token)
	return newApp(api, &user)
}

func newApp(api *apiclient.Client, user *domain.User) *App {
	sess := &Session{
		API:    api,
		Theme:  theme.New(),
		Styles: NewStyles(),
		User:   user,
	}
	spin := spinner.New()
	spin.Spinner = spinner.Dot
	spin.Style = lipgloss.NewStyle().Foreground(theme.Primary)

	return &App{sess: sess, screen: startScreen(sess), spin: spin, help: help.New()}
}

// startScreen est le premier écran affiché, et celui où l'on revient à la
// déconnexion ou à l'expiration de la session.
func startScreen(s *Session) Screen { return newHomeScreen(s) }

// Init lance le spinner et l'écran de démarrage.
func (a *App) Init() tea.Cmd {
	return tea.Batch(a.spin.Tick, a.screen.Init())
}

// Update traite les messages globaux puis délègue à l'écran courant.
func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.sess.Width, a.sess.Height = msg.Width, msg.Height
		a.help.Width = msg.Width

	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return a, tea.Quit
		}

	case spinner.TickMsg:
		var cmd tea.Cmd
		a.spin, cmd = a.spin.Update(msg)
		return a, cmd

	case navigateMsg:
		a.sess.Busy = false
		a.screen = msg.screen
		return a, a.screen.Init()

	case toastMsg:
		return a, a.showToast(msg.text, msg.isErr)

	case doneMsg:
		a.sess.Busy = false
		if msg.apply != nil {
			msg.apply(a.sess)
		}
		var cmds []tea.Cmd
		if msg.toast != "" {
			cmds = append(cmds, a.showToast(msg.toast, false))
		}
		if msg.next != nil {
			a.screen = msg.next(a.sess)
			cmds = append(cmds, a.screen.Init())
		}
		return a, tea.Batch(cmds...)

	case errMsg:
		a.sess.Busy = false
		if apiclient.IsCode(msg.err, "UNAUTHORIZED") && a.sess.LoggedIn() {
			a.sess.Logout()
			a.screen = startScreen(a.sess)
			return a, tea.Batch(a.showToast("Session expirée : reconnectez-vous.", true), a.screen.Init())
		}
		// L'écran reçoit aussi l'erreur (pour arrêter un chargement, etc.).
		next, cmd := a.screen.Update(msg)
		a.screen = next
		return a, tea.Batch(cmd, a.showToast(errorText(msg.err), true))

	case clearToastMsg:
		if msg.id == a.toastID {
			a.toast = ""
		}
		return a, nil
	}

	next, cmd := a.screen.Update(msg)
	a.screen = next
	return a, cmd
}

func (a *App) showToast(text string, isErr bool) tea.Cmd {
	a.toastID++
	a.toast, a.toastKO = text, isErr
	id := a.toastID
	return tea.Tick(toastDuration, func(time.Time) tea.Msg { return clearToastMsg{id} })
}

// errorText produit un message lisible pour l'utilisateur.
func errorText(err error) string {
	if errors.Is(err, apiclient.ErrUnreachable) {
		return "Serveur injoignable : vérifiez qu'il est démarré."
	}
	return "Erreur : " + err.Error()
}

// View assemble en-tête, écran courant, notification et barre d'aide.
func (a *App) View() string {
	st := a.sess.Styles
	width := a.sess.Width
	if width <= 0 {
		width = 80
	}

	user := st.Muted.Render("non connecté")
	if a.sess.LoggedIn() {
		user = st.Muted.Render(a.sess.User.Email)
	}
	title := a.sess.Theme.Title.Render("E-Go") + st.Header.Render(a.screen.Title())
	gap := max(1, width-lipgloss.Width(title)-lipgloss.Width(user)-1)
	header := title + strings.Repeat(" ", gap) + user
	rule := st.Muted.Render(strings.Repeat("─", width))

	status := ""
	switch {
	case a.sess.Busy:
		status = a.spin.View() + " " + st.Muted.Render("chargement…")
	case a.toast != "" && a.toastKO:
		status = st.ToastErr.Render(a.toast)
	case a.toast != "":
		status = st.ToastOK.Render(a.toast)
	}

	footer := a.help.ShortHelpView(a.screen.Keys())

	return lipgloss.JoinVertical(lipgloss.Left,
		header, rule, "", a.screen.View(), "", status, footer,
	)
}
