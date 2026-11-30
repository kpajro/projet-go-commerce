package admin

import (
	"errors"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"
)

// formScreen affiche un formulaire huh et lance submit une fois rempli.
// Après un échec, le formulaire est reconstruit avec les valeurs saisies.
type formScreen struct {
	sess   *Session
	title  string
	intro  string
	build  func() *huh.Form
	submit func() tea.Cmd
	back   func(*Session) Screen

	form       *huh.Form
	submitting bool
}

const formWidth = 64

func newForm(groups ...*huh.Group) *huh.Form {
	return huh.NewForm(groups...).WithTheme(huh.ThemeCharm()).WithWidth(formWidth).WithShowHelp(true)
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

// confirmScreen demande une confirmation (huh.Confirm) avant une action.
func confirmScreen(s *Session, title, question string, back func(*Session) Screen, action func() tea.Cmd) Screen {
	ok := false
	f := &formScreen{sess: s, title: title, back: back}
	f.build = func() *huh.Form {
		ok = false
		return newForm(huh.NewGroup(
			huh.NewConfirm().Title(question).Affirmative("Oui").Negative("Non").Value(&ok),
		))
	}
	f.submit = func() tea.Cmd {
		if !ok {
			return func() tea.Msg { return doneMsg{next: back} }
		}
		return action()
	}
	return f
}

func required(v string) error {
	if strings.TrimSpace(v) == "" {
		return errors.New("champ obligatoire")
	}
	return nil
}
