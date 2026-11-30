package client

import (
	"context"
	"errors"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"

	"github.com/pajro/pgo/internal/apiclient"
	"github.com/pajro/pgo/internal/domain"
)

// Entrées du menu d'accueil liées au compte (F1).
func init() {
	registerHomeEntry(homeEntry{order: 1, label: "Se connecter", visible: loggedOut,
		open: func(s *Session) (Screen, tea.Cmd) { return newLoginScreen(s, ""), nil }})
	registerHomeEntry(homeEntry{order: 2, label: "Créer un compte", visible: loggedOut,
		open: func(s *Session) (Screen, tea.Cmd) { return newRegisterScreen(s), nil }})
	registerHomeEntry(homeEntry{order: 3, label: "Confirmer mon compte (code reçu)", visible: loggedOut,
		open: func(s *Session) (Screen, tea.Cmd) { return newConfirmScreen(s, "", ""), nil }})
	registerHomeEntry(homeEntry{order: 4, label: "Mot de passe oublié", visible: loggedOut,
		open: func(s *Session) (Screen, tea.Cmd) { return newForgotScreen(s), nil }})
	registerHomeEntry(homeEntry{order: 90, label: "Se déconnecter", visible: loggedIn,
		open: func(s *Session) (Screen, tea.Cmd) {
			return nil, func() tea.Msg {
				return doneMsg{apply: (*Session).Logout, toast: "Vous êtes déconnecté."}
			}
		}})
}

// ---------- validations des champs ----------

func validateEmail(v string) error { return domain.ValidateEmail(domain.NormalizeEmail(v)) }

func validatePassword(v string) error { return domain.ValidatePassword(v) }

func required(v string) error {
	if strings.TrimSpace(v) == "" {
		return errors.New("champ obligatoire")
	}
	return nil
}

func validateCode(v string) error {
	v = strings.TrimSpace(v)
	if len(v) != 6 || strings.Trim(v, "0123456789") != "" {
		return errors.New("6 chiffres attendus")
	}
	return nil
}

// sameAs vérifie qu'une confirmation de mot de passe est identique.
func sameAs(other *string) func(string) error {
	return func(v string) error {
		if v != *other {
			return errors.New("les deux mots de passe sont différents")
		}
		return nil
	}
}

func demoIntro(code string) string {
	if code == "" {
		return ""
	}
	return "Email simulé : votre code est " + code
}

// ---------- écrans ----------

func newLoginScreen(s *Session, email string) Screen {
	var password string
	f := &formScreen{sess: s, title: "Connexion", back: backHome}
	f.build = func() *huh.Form {
		password = ""
		return newForm(huh.NewGroup(
			huh.NewInput().Title("Email").Placeholder("vous@exemple.fr").Value(&email).Validate(validateEmail),
			huh.NewInput().Title("Mot de passe").EchoMode(huh.EchoModePassword).Value(&password).Validate(required),
		))
	}
	f.submit = func() tea.Cmd {
		e, p := domain.NormalizeEmail(email), password
		return call(func(ctx context.Context) tea.Msg {
			res, err := s.API.Login(ctx, e, p)
			if apiclient.IsCode(err, "ACCOUNT_NOT_CONFIRMED") {
				return doneMsg{
					toast: "Compte non confirmé : saisissez le code reçu par email.",
					next:  func(s *Session) Screen { return newConfirmScreen(s, e, "") },
				}
			}
			if err != nil {
				return failed(err)
			}
			user := res.User
			return doneMsg{
				apply: func(s *Session) { s.User = &user },
				toast: "Bienvenue " + user.Email + " !",
				next:  backHome,
			}
		})
	}
	return f
}

func newRegisterScreen(s *Session) Screen {
	var email, password, confirm string
	f := &formScreen{sess: s, title: "Créer un compte", back: backHome,
		intro: "Un code de confirmation vous sera envoyé par email."}
	f.build = func() *huh.Form {
		return newForm(huh.NewGroup(
			huh.NewInput().Title("Email").Placeholder("vous@exemple.fr").Value(&email).Validate(validateEmail),
			huh.NewInput().Title("Mot de passe").Description("8 caractères minimum").
				EchoMode(huh.EchoModePassword).Value(&password).Validate(validatePassword),
			huh.NewInput().Title("Confirmez le mot de passe").
				EchoMode(huh.EchoModePassword).Value(&confirm).Validate(sameAs(&password)),
		))
	}
	f.submit = func() tea.Cmd {
		e, p := domain.NormalizeEmail(email), password
		return call(func(ctx context.Context) tea.Msg {
			res, err := s.API.Register(ctx, e, p)
			if err != nil {
				return failed(err)
			}
			return doneMsg{
				toast: res.Message,
				next:  func(s *Session) Screen { return newConfirmScreen(s, e, res.DemoCode) },
			}
		})
	}
	return f
}

func newConfirmScreen(s *Session, email, demoCode string) Screen {
	code := demoCode
	f := &formScreen{sess: s, title: "Confirmation du compte", back: backHome, intro: demoIntro(demoCode)}
	f.build = func() *huh.Form {
		return newForm(huh.NewGroup(
			huh.NewInput().Title("Email").Value(&email).Validate(validateEmail),
			huh.NewInput().Title("Code de confirmation").Placeholder("123456").CharLimit(6).
				Value(&code).Validate(validateCode),
		))
	}
	f.submit = func() tea.Cmd {
		e, c := domain.NormalizeEmail(email), strings.TrimSpace(code)
		return call(func(ctx context.Context) tea.Msg {
			res, err := s.API.Confirm(ctx, e, c)
			if err != nil {
				return failed(err)
			}
			return doneMsg{
				toast: res.Message,
				next:  func(s *Session) Screen { return newLoginScreen(s, e) },
			}
		})
	}
	return f
}

func newForgotScreen(s *Session) Screen {
	var email string
	f := &formScreen{sess: s, title: "Mot de passe oublié", back: backHome,
		intro: "Saisissez votre email : un code de réinitialisation vous sera envoyé."}
	f.build = func() *huh.Form {
		return newForm(huh.NewGroup(
			huh.NewInput().Title("Email").Placeholder("vous@exemple.fr").Value(&email).Validate(validateEmail),
		))
	}
	f.submit = func() tea.Cmd {
		e := domain.NormalizeEmail(email)
		return call(func(ctx context.Context) tea.Msg {
			res, err := s.API.ForgotPassword(ctx, e)
			if err != nil {
				return failed(err)
			}
			return doneMsg{
				toast: res.Message,
				next:  func(s *Session) Screen { return newResetScreen(s, e, res.DemoCode) },
			}
		})
	}
	return f
}

func newResetScreen(s *Session, email, demoCode string) Screen {
	code := demoCode
	var password, confirm string
	f := &formScreen{sess: s, title: "Nouveau mot de passe", back: backHome, intro: demoIntro(demoCode)}
	f.build = func() *huh.Form {
		return newForm(huh.NewGroup(
			huh.NewInput().Title("Email").Value(&email).Validate(validateEmail),
			huh.NewInput().Title("Code reçu").CharLimit(6).Value(&code).Validate(validateCode),
			huh.NewInput().Title("Nouveau mot de passe").Description("8 caractères minimum").
				EchoMode(huh.EchoModePassword).Value(&password).Validate(validatePassword),
			huh.NewInput().Title("Confirmez le mot de passe").
				EchoMode(huh.EchoModePassword).Value(&confirm).Validate(sameAs(&password)),
		))
	}
	f.submit = func() tea.Cmd {
		e, c, p := domain.NormalizeEmail(email), strings.TrimSpace(code), password
		return call(func(ctx context.Context) tea.Msg {
			res, err := s.API.ResetPassword(ctx, e, c, p)
			if err != nil {
				return failed(err)
			}
			return doneMsg{
				toast: res.Message,
				next:  func(s *Session) Screen { return newLoginScreen(s, e) },
			}
		})
	}
	return f
}
