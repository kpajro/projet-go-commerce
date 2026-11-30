package admin

import (
	"context"
	"errors"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"

	"github.com/pajro/pgo/internal/domain"
)

// errNotAdmin : un compte client ne peut pas ouvrir l'application admin.
var errNotAdmin = errors.New("accès réservé aux administrateurs")

// newLoginScreen : connexion avec vérification du rôle admin.
func newLoginScreen(s *Session) Screen {
	var email, password string
	f := &formScreen{sess: s, title: "Connexion administrateur",
		intro: "Seuls les comptes administrateur peuvent se connecter ici.",
		back:  func(s *Session) Screen { return newLoginScreen(s) },
	}
	f.build = func() *huh.Form {
		password = ""
		return newForm(huh.NewGroup(
			huh.NewInput().Title("Email").Value(&email).
				Validate(func(v string) error { return domain.ValidateEmail(domain.NormalizeEmail(v)) }),
			huh.NewInput().Title("Mot de passe").EchoMode(huh.EchoModePassword).Value(&password).Validate(required),
		))
	}
	f.submit = func() tea.Cmd {
		e, p := domain.NormalizeEmail(email), password
		return call(func(ctx context.Context) tea.Msg {
			res, err := s.API.Login(ctx, e, p)
			if err != nil {
				return failed(err)
			}
			if !res.User.IsAdmin() {
				s.API.SetToken("")
				return failed(errNotAdmin)
			}
			user := res.User
			return doneMsg{
				apply: func(s *Session) { s.User = &user },
				toast: "Connecté en tant que " + user.Email,
				next:  func(s *Session) Screen { return newHomeScreen(s) },
			}
		})
	}
	return f
}
