package client

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"

	"github.com/pajro/pgo/internal/domain"
	"github.com/pajro/pgo/internal/tui/theme"
)

func init() {
	registerHomeEntry(homeEntry{order: 20, label: "Mon panier", visible: loggedIn,
		open: func(s *Session) (Screen, tea.Cmd) { return newCartScreen(s), nil }})
}

var (
	keyPlus   = key.NewBinding(key.WithKeys("+", "="), key.WithHelp("+/-", "quantité"))
	keyMinus  = key.NewBinding(key.WithKeys("-"))
	keyDelete = key.NewBinding(key.WithKeys("d", "delete"), key.WithHelp("d", "supprimer"))
	keyAdd    = key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "ajouter au panier"))
)

// cartMsg transporte le panier à jour renvoyé par l'API.
type cartMsg struct{ cart domain.Cart }

// cartScreen affiche le panier et permet d'en modifier les lignes.
type cartScreen struct {
	sess   *Session
	table  table.Model
	cart   domain.Cart
	loaded bool
	// confirm est le formulaire de confirmation de suppression (nil sinon).
	confirm   *huh.Form
	confirmed bool
	deleting  domain.CartItem
}

func newCartScreen(s *Session) *cartScreen {
	t := table.New(
		table.WithColumns([]table.Column{
			{Title: "Référence", Width: 11},
			{Title: "Produit", Width: 28},
			{Title: "Qté", Width: 4},
			{Title: "Prix unit. TTC", Width: 15},
			{Title: "Total TTC", Width: 13},
		}),
		table.WithFocused(true),
	)
	st := table.DefaultStyles()
	st.Header = st.Header.BorderStyle(lipgloss.NormalBorder()).BorderBottom(true).
		BorderForeground(theme.Muted).Bold(true)
	st.Selected = st.Selected.Foreground(theme.Accent).Bold(true)
	t.SetStyles(st)
	t.SetHeight(max(4, s.Height-16))
	return &cartScreen{sess: s, table: t}
}

func (c *cartScreen) Title() string { return " · Mon panier" }

func (c *cartScreen) Init() tea.Cmd {
	c.sess.Busy = true
	return call(func(ctx context.Context) tea.Msg {
		cart, err := c.sess.API.Cart(ctx)
		if err != nil {
			return failed(err)
		}
		return cartMsg{cart}
	})
}

// change lance une modification du panier (quantité ou suppression).
func (c *cartScreen) change(fn func(ctx context.Context) (domain.Cart, error)) tea.Cmd {
	c.sess.Busy = true
	return call(func(ctx context.Context) tea.Msg {
		cart, err := fn(ctx)
		if err != nil {
			return failed(err)
		}
		return cartMsg{cart}
	})
}

func (c *cartScreen) selected() (domain.CartItem, bool) {
	i := c.table.Cursor()
	if i < 0 || i >= len(c.cart.Items) {
		return domain.CartItem{}, false
	}
	return c.cart.Items[i], true
}

func (c *cartScreen) refresh() {
	rows := make([]table.Row, 0, len(c.cart.Items))
	for _, it := range c.cart.Items {
		rows = append(rows, table.Row{
			it.BusinessID, truncate(it.Name, 28), strconv.Itoa(it.Quantity), euro(it.UnitPriceTTC), euro(it.LineTTC),
		})
	}
	c.table.SetRows(rows)
	if c.table.Cursor() >= len(rows) && len(rows) > 0 {
		c.table.SetCursor(len(rows) - 1)
	}
}

func (c *cartScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case cartMsg:
		c.sess.Busy = false
		c.loaded = true
		c.cart = msg.cart
		c.refresh()
		return c, nil
	case errMsg:
		c.sess.Busy = false
		return c, nil
	case tea.WindowSizeMsg:
		c.table.SetHeight(max(4, c.sess.Height-16))
		return c, nil
	}

	if c.confirm != nil {
		return c.updateConfirm(msg)
	}

	km, ok := msg.(tea.KeyMsg)
	if !ok {
		return c, nil
	}
	it, has := c.selected()
	switch {
	case key.Matches(km, keyBack):
		return c, navigate(newHomeScreen(c.sess))
	case key.Matches(km, keyReload):
		return c, c.Init()
	case key.Matches(km, keyPlus) && has:
		if it.Quantity >= domain.MaxQuantity {
			return c, toast(fmt.Sprintf("Quantité maximale : %d", domain.MaxQuantity))
		}
		return c, c.change(func(ctx context.Context) (domain.Cart, error) {
			return c.sess.API.SetCartQuantity(ctx, it.BusinessID, it.Quantity+1)
		})
	case key.Matches(km, keyMinus) && has:
		if it.Quantity <= 1 {
			return c, c.askDelete(it)
		}
		return c, c.change(func(ctx context.Context) (domain.Cart, error) {
			return c.sess.API.SetCartQuantity(ctx, it.BusinessID, it.Quantity-1)
		})
	case key.Matches(km, keyDelete) && has:
		return c, c.askDelete(it)
	}
	if next, cmd, handled := c.extraKeys(km); handled {
		return next, cmd
	}
	var cmd tea.Cmd
	c.table, cmd = c.table.Update(km)
	return c, cmd
}

// extraKeys est le point d'extension des actions du panier (paiement, ajouté
// par la branche commandes-paiement). Par défaut, aucune action.
var cartExtraKeys = func(c *cartScreen, km tea.KeyMsg) (Screen, tea.Cmd, bool) { return nil, nil, false }

func (c *cartScreen) extraKeys(km tea.KeyMsg) (Screen, tea.Cmd, bool) { return cartExtraKeys(c, km) }

// askDelete ouvre une confirmation huh avant de supprimer une ligne.
func (c *cartScreen) askDelete(it domain.CartItem) tea.Cmd {
	c.deleting, c.confirmed = it, false
	c.confirm = huh.NewForm(huh.NewGroup(
		huh.NewConfirm().
			Title("Retirer « " + it.Name + " » du panier ?").
			Affirmative("Oui, retirer").Negative("Annuler").
			Value(&c.confirmed),
	)).WithTheme(huh.ThemeCharm()).WithWidth(formWidth).WithShowHelp(false)
	return c.confirm.Init()
}

func (c *cartScreen) updateConfirm(msg tea.Msg) (Screen, tea.Cmd) {
	if km, ok := msg.(tea.KeyMsg); ok && km.String() == "esc" {
		c.confirm = nil
		return c, nil
	}
	m, cmd := c.confirm.Update(msg)
	if f, ok := m.(*huh.Form); ok {
		c.confirm = f
	}
	switch c.confirm.State {
	case huh.StateCompleted:
		c.confirm = nil
		if !c.confirmed {
			return c, nil
		}
		ref := c.deleting.BusinessID
		return c, tea.Batch(cmd, c.change(func(ctx context.Context) (domain.Cart, error) {
			return c.sess.API.RemoveFromCart(ctx, ref)
		}))
	case huh.StateAborted:
		c.confirm = nil
		return c, nil
	}
	return c, cmd
}

func (c *cartScreen) View() string {
	st := c.sess.Styles
	if c.confirm != nil {
		return c.confirm.View()
	}
	if !c.loaded {
		return st.Muted.Render("Chargement du panier…")
	}
	var b strings.Builder
	b.WriteString(st.Muted.Render("Panier " + c.cart.BusinessID))
	b.WriteString("\n\n")
	if len(c.cart.Items) == 0 {
		b.WriteString("Votre panier est vide. Parcourez le catalogue et appuyez sur « a » pour ajouter un produit.\n")
		return b.String()
	}
	b.WriteString(c.table.View() + "\n\n")
	totals := lipgloss.JoinVertical(lipgloss.Right,
		fmt.Sprintf("Articles : %d", c.cart.ItemCount),
		"Total HT : "+euro(c.cart.TotalHTC),
		fmt.Sprintf("TVA (%.0f %%) : %s", domain.VATRate*100, euro(c.cart.TotalVAT)),
		"Livraison : "+st.Price.Render("offerte"),
		st.Total.Render("Total TTC : "+euro(c.cart.TotalTTC)),
	)
	b.WriteString(c.sess.Theme.Box.Render(totals))
	return b.String()
}

func (c *cartScreen) Keys() []key.Binding {
	if c.confirm != nil {
		return []key.Binding{keyEnter, keyBack}
	}
	return append([]key.Binding{keyUp, keyDown, keyPlus, keyDelete}, cartExtraHelp...)
}

// cartExtraHelp complète la barre d'aide du panier (ex. « p : payer »).
var cartExtraHelp = []key.Binding{keyReload, keyBack}

// ---------- ajout au panier depuis le catalogue ----------

// errNotLoggedIn : ajouter au panier exige d'être connecté.
var errNotLoggedIn = errors.New("connectez-vous pour ajouter des produits au panier")

// addToCart ajoute un produit et affiche une notification.
func addToCart(s *Session, p domain.Product, qty int) tea.Cmd {
	if !s.LoggedIn() {
		return func() tea.Msg { return failed(errNotLoggedIn) }
	}
	s.Busy = true
	return call(func(ctx context.Context) tea.Msg {
		cart, err := s.API.AddToCart(ctx, p.BusinessID, qty)
		if err != nil {
			return failed(err)
		}
		return doneMsg{toast: fmt.Sprintf("%d × %s ajouté au panier (total %s)", qty, p.Name, euro(cart.TotalTTC))}
	})
}

// newQuantityScreen demande une quantité puis ajoute le produit au panier.
func newQuantityScreen(s *Session, p domain.Product, back Screen) Screen {
	qty := "1"
	f := &formScreen{sess: s, title: "Ajouter au panier", back: func(*Session) Screen { return back },
		intro: p.Name + " — " + euro(p.PriceTTC) + " TTC"}
	f.build = func() *huh.Form {
		return newForm(huh.NewGroup(
			huh.NewInput().Title("Quantité").Description("entre 1 et 99").CharLimit(2).Value(&qty).
				Validate(func(v string) error {
					n, err := strconv.Atoi(strings.TrimSpace(v))
					if err != nil {
						return errors.New("nombre attendu")
					}
					return domain.ValidateQuantity(n)
				}),
		))
	}
	f.submit = func() tea.Cmd {
		n, _ := strconv.Atoi(strings.TrimSpace(qty))
		add := addToCart(s, p, n)
		return func() tea.Msg {
			msg := add()
			if done, ok := msg.(doneMsg); ok {
				done.next = func(*Session) Screen { return back }
				return done
			}
			return msg
		}
	}
	return f
}
