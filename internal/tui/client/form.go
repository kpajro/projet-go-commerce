package client

import (
	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"
)

// formScreen affiche un formulaire huh et lance submit une fois rempli.
// Les champs sont liés à des variables (huh.Input.Value(&x)) : si l'appel
// échoue, le formulaire est reconstruit avec les valeurs déjà saisies.
type formScreen struct {
	sess  *Session
	title string
	intro string
	// build construit le formulaire (appelé à l'ouverture et après une erreur).
	build func() *huh.Form
	// submit lance l'appel réseau ; il renvoie doneMsg ou errMsg.
	submit func() tea.Cmd
	// back construit l'écran affiché sur Échap.
	back func(*Session) Screen

	form       *huh.Form
	submitting bool
}

// formWidth borne la largeur des formulaires.
const formWidth = 60

func newForm(groups ...*huh.Group) *huh.Form {
	return huh.NewForm(groups...).
		WithTheme(huh.ThemeCharm()).
		WithWidth(formWidth).
		WithShowHelp(true)
}

func (f *formScreen) Title() string { return " · " + f.title }

func (f *formScreen) Init() tea.Cmd {
	f.form = f.build()
	f.submitting = false
	return f.form.Init()
}

func (f *formScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case errMsg:
		// Échec de l'appel : on rouvre le formulaire, valeurs conservées.
		return f, f.Init()
	case tea.KeyMsg:
		if msg.String() == "esc" && !f.submitting {
			return f, navigate(f.back(f.sess))
		}
	}
	if f.submitting {
		return f, nil
	}

	m, cmd := f.form.Update(msg)
	if form, ok := m.(*huh.Form); ok {
		f.form = form
	}
	switch f.form.State {
	case huh.StateCompleted:
		f.submitting = true
		f.sess.Busy = true
		return f, tea.Batch(cmd, f.submit())
	case huh.StateAborted:
		return f, navigate(f.back(f.sess))
	}
	return f, cmd
}

func (f *formScreen) View() string {
	view := f.form.View()
	if f.submitting {
		view = f.sess.Styles.Muted.Render("Envoi en cours…")
	}
	if f.intro == "" {
		return view
	}
	return f.sess.Styles.Muted.Render(f.intro) + "\n\n" + view
}

func (f *formScreen) Keys() []key.Binding { return []key.Binding{keyBack} }

// backHome renvoie à l'accueil.
func backHome(s *Session) Screen { return newHomeScreen(s) }
