package admin

import (
	"context"
	"fmt"
	"strconv"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"

	"github.com/pajro/pgo/internal/domain"
)

func init() {
	registerHomeEntry(homeEntry{order: 20, label: "Utilisateurs", open: func(s *Session) Screen { return newUsersScreen(s) }})
}

var keyConfirm = key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "confirmer le compte"))

type usersMsg []domain.User

// usersScreen liste les comptes : création, modification, suppression, confirmation.
type usersScreen struct {
	sess   *Session
	table  table.Model
	users  []domain.User
	loaded bool
}

func newUsersScreen(s *Session) *usersScreen {
	return &usersScreen{sess: s, table: newTable([]table.Column{
		{Title: "ID", Width: 5}, {Title: "Email", Width: 32}, {Title: "Rôle", Width: 8},
		{Title: "Confirmé", Width: 9}, {Title: "Inscrit le", Width: 12},
	}, s.Height-12)}
}

func (u *usersScreen) Title() string { return " · Utilisateurs" }

func (u *usersScreen) Init() tea.Cmd {
	u.sess.Busy = true
	return call(func(ctx context.Context) tea.Msg {
		list, err := u.sess.API.AdminUsers(ctx)
		if err != nil {
			return failed(err)
		}
		return usersMsg(list)
	})
}

func (u *usersScreen) selected() (domain.User, bool) {
	i := u.table.Cursor()
	if i < 0 || i >= len(u.users) {
		return domain.User{}, false
	}
	return u.users[i], true
}

// action lance un appel admin puis recharge la liste.
func (u *usersScreen) action(done string, fn func(ctx context.Context) error) tea.Cmd {
	u.sess.Busy = true
	return call(func(ctx context.Context) tea.Msg {
		if err := fn(ctx); err != nil {
			return failed(err)
		}
		return doneMsg{toast: done, next: func(*Session) Screen { return u }}
	})
}

func (u *usersScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case usersMsg:
		u.sess.Busy, u.loaded, u.users = false, true, msg
		rows := make([]table.Row, 0, len(msg))
		for _, usr := range msg {
			confirmed := "non"
			if usr.IsConfirmed {
				confirmed = "oui"
			}
			rows = append(rows, table.Row{strconv.FormatInt(usr.ID, 10), truncate(usr.Email, 32),
				string(usr.Role), confirmed, usr.CreatedAt.Local().Format("02/01/2006")})
		}
		u.table.SetRows(rows)
		if u.table.Cursor() >= len(rows) {
			u.table.SetCursor(max(0, len(rows)-1))
		}
		return u, nil
	case errMsg:
		u.sess.Busy = false
		return u, nil
	case tea.WindowSizeMsg:
		u.table.SetHeight(max(4, u.sess.Height-12))
		return u, nil
	case tea.KeyMsg:
		usr, has := u.selected()
		switch {
		case key.Matches(msg, keyBack):
			return u, navigate(newHomeScreen(u.sess))
		case key.Matches(msg, keyReload):
			return u, u.Init()
		case key.Matches(msg, keyNew):
			return u, navigate(newUserCreateScreen(u.sess, u))
		case key.Matches(msg, keyEdit) && has:
			return u, navigate(newUserEditScreen(u.sess, usr, u))
		case key.Matches(msg, keyConfirm) && has:
			if usr.IsConfirmed {
				return u, toast("Ce compte est déjà confirmé.")
			}
			return u, u.action("Compte "+usr.Email+" confirmé.", func(ctx context.Context) error {
				_, err := u.sess.API.AdminConfirmUser(ctx, usr.ID)
				return err
			})
		case key.Matches(msg, keyDelete) && has:
			return u, navigate(confirmScreen(u.sess, "Supprimer un compte",
				fmt.Sprintf("Supprimer le compte %s ? Cette action est définitive.", usr.Email),
				func(*Session) Screen { return u },
				func() tea.Cmd {
					return u.action("Compte "+usr.Email+" supprimé.", func(ctx context.Context) error {
						return u.sess.API.AdminDeleteUser(ctx, usr.ID)
					})
				}))
		}
	}
	var cmd tea.Cmd
	u.table, cmd = u.table.Update(msg)
	return u, cmd
}

func (u *usersScreen) View() string {
	if !u.loaded {
		return u.sess.Styles.Muted.Render("Chargement des comptes…")
	}
	return u.table.View() + "\n" + u.sess.Styles.Muted.Render(fmt.Sprintf("%d compte(s)", len(u.users)))
}

func (u *usersScreen) Keys() []key.Binding {
	return []key.Binding{keyUp, keyDown, keyNew, keyEdit, keyConfirm, keyDelete, keyReload, keyBack}
}

// ---------- formulaires ----------

func roleOptions() []huh.Option[domain.Role] {
	return []huh.Option[domain.Role]{
		huh.NewOption("Client", domain.RoleClient),
		huh.NewOption("Administrateur", domain.RoleAdmin),
	}
}

func validEmail(v string) error { return domain.ValidateEmail(domain.NormalizeEmail(v)) }

func newUserCreateScreen(s *Session, back *usersScreen) Screen {
	var email, password string
	role := domain.RoleClient
	confirmed := true
	f := &formScreen{sess: s, title: "Nouveau compte", back: func(*Session) Screen { return back }}
	f.build = func() *huh.Form {
		return newForm(huh.NewGroup(
			huh.NewInput().Title("Email").Value(&email).Validate(validEmail),
			huh.NewInput().Title("Mot de passe").Description("8 caractères minimum").
				EchoMode(huh.EchoModePassword).Value(&password).Validate(domain.ValidatePassword),
			huh.NewSelect[domain.Role]().Title("Rôle").Options(roleOptions()...).Value(&role),
			huh.NewConfirm().Title("Compte déjà confirmé ?").Affirmative("Oui").Negative("Non").Value(&confirmed),
		))
	}
	f.submit = func() tea.Cmd {
		e, p, r, c := domain.NormalizeEmail(email), password, role, confirmed
		return call(func(ctx context.Context) tea.Msg {
			usr, err := s.API.AdminCreateUser(ctx, e, p, r, c)
			if err != nil {
				return failed(err)
			}
			return doneMsg{toast: "Compte " + usr.Email + " créé.", next: func(*Session) Screen { return back }}
		})
	}
	return f
}

func newUserEditScreen(s *Session, usr domain.User, back *usersScreen) Screen {
	email, role := usr.Email, usr.Role
	f := &formScreen{sess: s, title: "Modifier " + usr.Email, back: func(*Session) Screen { return back }}
	f.build = func() *huh.Form {
		return newForm(huh.NewGroup(
			huh.NewInput().Title("Email").Value(&email).Validate(validEmail),
			huh.NewSelect[domain.Role]().Title("Rôle").Options(roleOptions()...).Value(&role),
		))
	}
	f.submit = func() tea.Cmd {
		e, r := domain.NormalizeEmail(email), role
		return call(func(ctx context.Context) tea.Msg {
			updated, err := s.API.AdminUpdateUser(ctx, usr.ID, &e, &r)
			if err != nil {
				return failed(err)
			}
			return doneMsg{toast: "Compte " + updated.Email + " modifié.", next: func(*Session) Screen { return back }}
		})
	}
	return f
}
