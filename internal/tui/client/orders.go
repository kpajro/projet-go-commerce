package client

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"

	"github.com/pajro/pgo/internal/domain"
	"github.com/pajro/pgo/internal/tui/theme"
)

var (
	keyPay    = key.NewBinding(key.WithKeys("p"), key.WithHelp("p", "payer"))
	keyCancel = key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "annuler la commande"))
)

func init() {
	registerHomeEntry(homeEntry{order: 30, label: "Mes commandes", visible: loggedIn,
		open: func(s *Session) (Screen, tea.Cmd) { return newOrdersScreen(s), nil }})

	// « p » dans le panier : création de la commande puis écran de paiement.
	cartExtraHelp = append([]key.Binding{keyPay}, cartExtraHelp...)
	cartExtraKeys = func(c *cartScreen, km tea.KeyMsg) (Screen, tea.Cmd, bool) {
		if !key.Matches(km, keyPay) {
			return nil, nil, false
		}
		if len(c.cart.Items) == 0 {
			return c, toast("Votre panier est vide."), true
		}
		return c, checkout(c.sess), true
	}
}

// checkout crée la commande à partir du panier et ouvre le paiement.
func checkout(s *Session) tea.Cmd {
	s.Busy = true
	return call(func(ctx context.Context) tea.Msg {
		order, err := s.API.Checkout(ctx)
		if err != nil {
			return failed(err)
		}
		return doneMsg{
			toast: "Commande " + order.BusinessID + " créée : procédez au paiement.",
			next:  func(s *Session) Screen { return newPaymentScreen(s, order) },
		}
	})
}

// ---------- paiement ----------

// cleanCard ne garde que les chiffres d'un numéro de carte saisi.
func cleanCard(v string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, v)
}

func validateCardField(v string) error {
	n := len(cleanCard(v))
	if n < 12 || n > 19 {
		return errors.New("12 à 19 chiffres")
	}
	return nil
}

func validateExpiry(v string) error {
	v = strings.TrimSpace(v)
	if len(v) != 5 || v[2] != '/' {
		return errors.New("format MM/AA")
	}
	m, err := strconv.Atoi(v[:2])
	if err != nil || m < 1 || m > 12 {
		return errors.New("mois invalide")
	}
	if _, err := strconv.Atoi(v[3:]); err != nil {
		return errors.New("année invalide")
	}
	return nil
}

func validateCVC(v string) error {
	v = strings.TrimSpace(v)
	if (len(v) != 3 && len(v) != 4) || strings.Trim(v, "0123456789") != "" {
		return errors.New("3 ou 4 chiffres")
	}
	return nil
}

// newPaymentScreen demande la carte bancaire et paie la commande.
// Le serveur valide la carte (Luhn, expiration, CVC) : les contrôles ici ne
// servent qu'à signaler les fautes de frappe au plus tôt.
func newPaymentScreen(s *Session, order domain.Order) Screen {
	var number, expiry, cvc string
	f := &formScreen{
		sess:  s,
		title: "Paiement " + order.BusinessID,
		back:  func(s *Session) Screen { return newOrderScreen(s, order.BusinessID) },
		intro: fmt.Sprintf("Montant à régler : %s TTC (livraison offerte)\n"+
			"Cartes de démo : 4242 4242 4242 4242 acceptée · 4000 0000 0000 0002 refusée · 4000 0000 0000 9995 fonds insuffisants",
			euro(order.TotalTTC)),
	}
	f.build = func() *huh.Form {
		cvc = "" // le CVC n'est jamais conservé après une tentative
		return newForm(huh.NewGroup(
			huh.NewInput().Title("Numéro de carte").Placeholder("4242 4242 4242 4242").CharLimit(23).
				Value(&number).Validate(validateCardField),
			huh.NewInput().Title("Date d'expiration").Placeholder("MM/AA").CharLimit(5).
				Value(&expiry).Validate(validateExpiry),
			huh.NewInput().Title("CVC").Placeholder("123").CharLimit(4).EchoMode(huh.EchoModePassword).
				Value(&cvc).Validate(validateCVC),
		))
	}
	f.submit = func() tea.Cmd {
		num, exp, code := cleanCard(number), strings.TrimSpace(expiry), strings.TrimSpace(cvc)
		return call(func(ctx context.Context) tea.Msg {
			paid, err := s.API.PayOrder(ctx, order.BusinessID, num, exp, code)
			if err != nil {
				return failed(err)
			}
			return doneMsg{
				toast: fmt.Sprintf("Paiement accepté : %s réglée (%s).", paid.BusinessID, euro(paid.TotalTTC)),
				next:  func(s *Session) Screen { return newOrderScreen(s, paid.BusinessID) },
			}
		})
	}
	return f
}

// ---------- liste des commandes ----------

type ordersMsg []domain.Order

type ordersScreen struct {
	sess   *Session
	table  table.Model
	orders []domain.Order
	loaded bool
}

func newOrdersScreen(s *Session) *ordersScreen {
	t := table.New(
		table.WithColumns([]table.Column{
			{Title: "Commande", Width: 11},
			{Title: "Date", Width: 16},
			{Title: "Statut", Width: 22},
			{Title: "Articles", Width: 8},
			{Title: "Total TTC", Width: 13},
		}),
		table.WithFocused(true),
	)
	st := table.DefaultStyles()
	st.Header = st.Header.BorderStyle(lipgloss.NormalBorder()).BorderBottom(true).
		BorderForeground(theme.Muted).Bold(true)
	st.Selected = st.Selected.Foreground(theme.Accent).Bold(true)
	t.SetStyles(st)
	t.SetHeight(max(4, s.Height-12))
	return &ordersScreen{sess: s, table: t}
}

func (o *ordersScreen) Title() string { return " · Mes commandes" }

func (o *ordersScreen) Init() tea.Cmd {
	o.sess.Busy = true
	return call(func(ctx context.Context) tea.Msg {
		list, err := o.sess.API.Orders(ctx)
		if err != nil {
			return failed(err)
		}
		return ordersMsg(list)
	})
}

func formatDate(t time.Time) string { return t.Local().Format("02/01/2006 15:04") }

func itemCount(o domain.Order) int {
	n := 0
	for _, it := range o.Items {
		n += it.Quantity
	}
	return n
}

func (o *ordersScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case ordersMsg:
		o.sess.Busy = false
		o.loaded = true
		o.orders = msg
		rows := make([]table.Row, 0, len(msg))
		for _, ord := range msg {
			rows = append(rows, table.Row{
				ord.BusinessID, formatDate(ord.CreatedAt), ord.Status.Label(),
				strconv.Itoa(itemCount(ord)), euro(ord.TotalTTC),
			})
		}
		o.table.SetRows(rows)
		return o, nil
	case errMsg:
		o.sess.Busy = false
		return o, nil
	case tea.WindowSizeMsg:
		o.table.SetHeight(max(4, o.sess.Height-12))
		return o, nil
	case tea.KeyMsg:
		switch {
		case key.Matches(msg, keyBack):
			return o, navigate(newHomeScreen(o.sess))
		case key.Matches(msg, keyReload):
			return o, o.Init()
		case key.Matches(msg, keyDetail):
			if i := o.table.Cursor(); i >= 0 && i < len(o.orders) {
				return o, navigate(newOrderScreen(o.sess, o.orders[i].BusinessID))
			}
			return o, nil
		}
	}
	var cmd tea.Cmd
	o.table, cmd = o.table.Update(msg)
	return o, cmd
}

func (o *ordersScreen) View() string {
	if !o.loaded {
		return o.sess.Styles.Muted.Render("Chargement des commandes…")
	}
	if len(o.orders) == 0 {
		return "Vous n'avez pas encore passé de commande."
	}
	return o.table.View()
}

func (o *ordersScreen) Keys() []key.Binding {
	return []key.Binding{keyUp, keyDown, keyDetail, keyReload, keyBack}
}

// ---------- détail d'une commande ----------

type orderMsg struct{ order domain.Order }

type orderScreen struct {
	sess   *Session
	ref    string
	order  domain.Order
	loaded bool
	vp     viewport.Model
}

func newOrderScreen(s *Session, ref string) *orderScreen {
	return &orderScreen{sess: s, ref: ref, vp: viewport.New(max(40, min(s.Width-4, 90)), max(6, s.Height-10))}
}

func (o *orderScreen) Title() string { return " · Commande " + o.ref }

func (o *orderScreen) Init() tea.Cmd {
	o.sess.Busy = true
	return call(func(ctx context.Context) tea.Msg {
		ord, err := o.sess.API.Order(ctx, o.ref)
		if err != nil {
			return failed(err)
		}
		return orderMsg{ord}
	})
}

func (o *orderScreen) canPay() bool { return o.loaded && o.order.Status == domain.StatusPending }

func (o *orderScreen) canCancel() bool {
	return o.loaded && o.order.Status.CanTransitionTo(domain.StatusCancelled)
}

func (o *orderScreen) content() string {
	st, th, ord := o.sess.Styles, o.sess.Theme, o.order
	var b strings.Builder
	b.WriteString(th.Title.Render(ord.BusinessID) + "  " + st.StatusBadge(ord.Status) + "\n")
	b.WriteString(st.Muted.Render("Passée le "+formatDate(ord.CreatedAt)) + "\n")
	if ord.Status == domain.StatusCancelled && ord.CancellationReason != "" {
		b.WriteString(th.Error.Render("Raison de l'annulation : "+ord.CancellationReason) + "\n")
	}
	b.WriteString("\n")
	for _, it := range ord.Items {
		b.WriteString(fmt.Sprintf("  %-30s × %-3d %12s\n", truncate(it.ProductName, 30), it.Quantity, euro(it.LineTTC)))
		b.WriteString(st.Muted.Render(fmt.Sprintf("    %s · %s TTC l'unité", it.BusinessID, euro(it.UnitPriceTTC))) + "\n")
	}
	b.WriteString("\n")
	b.WriteString(fmt.Sprintf("  Total HT  : %s\n", euro(ord.TotalHTC)))
	b.WriteString(fmt.Sprintf("  TVA       : %s\n", euro(domain.Round2(ord.TotalTTC-ord.TotalHTC))))
	b.WriteString("  " + st.Total.Render("Total TTC : "+euro(ord.TotalTTC)) + "\n")
	if p := ord.Payment; p != nil {
		state := th.Success.Render("accepté")
		if p.Status == domain.PaymentRefused {
			state = th.Error.Render("refusé")
		}
		b.WriteString(fmt.Sprintf("\n  Paiement %s : %s •••• %s (exp. %s) le %s\n",
			state, p.CardBrand, p.CardLast4, p.Expiry, formatDate(p.CreatedAt)))
	}
	if o.canPay() {
		b.WriteString("\n" + th.Warning.Render("En attente de paiement : appuyez sur « p » pour payer.") + "\n")
	}
	return b.String()
}

func (o *orderScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case orderMsg:
		o.sess.Busy = false
		o.loaded = true
		o.order = msg.order
		o.vp.SetContent(o.content())
		return o, nil
	case errMsg:
		o.sess.Busy = false
		return o, nil
	case tea.WindowSizeMsg:
		o.vp.Width, o.vp.Height = max(40, min(o.sess.Width-4, 90)), max(6, o.sess.Height-10)
		return o, nil
	case tea.KeyMsg:
		switch {
		case key.Matches(msg, keyBack):
			return o, navigate(newOrdersScreen(o.sess))
		case key.Matches(msg, keyReload):
			return o, o.Init()
		case key.Matches(msg, keyPay) && o.canPay():
			return o, navigate(newPaymentScreen(o.sess, o.order))
		case key.Matches(msg, keyCancel) && o.canCancel():
			return o, navigate(newCancelScreen(o.sess, o.order))
		}
	}
	var cmd tea.Cmd
	o.vp, cmd = o.vp.Update(msg)
	return o, cmd
}

func (o *orderScreen) View() string {
	if !o.loaded {
		return o.sess.Styles.Muted.Render("Chargement de la commande…")
	}
	return o.vp.View()
}

func (o *orderScreen) Keys() []key.Binding {
	keys := []key.Binding{keyUp, keyDown}
	if o.canPay() {
		keys = append(keys, keyPay)
	}
	if o.canCancel() {
		keys = append(keys, keyCancel)
	}
	return append(keys, keyReload, keyBack)
}

// ---------- annulation ----------

// newCancelScreen demande une raison (obligatoire) et une confirmation.
func newCancelScreen(s *Session, order domain.Order) Screen {
	var reason string
	confirmed := false
	back := func(s *Session) Screen { return newOrderScreen(s, order.BusinessID) }
	f := &formScreen{sess: s, title: "Annuler " + order.BusinessID, back: back,
		intro: "Statut actuel : " + order.Status.Label() + " · " + euro(order.TotalTTC) + " TTC"}
	f.build = func() *huh.Form {
		confirmed = false
		return newForm(huh.NewGroup(
			huh.NewText().Title("Raison de l'annulation").CharLimit(300).Value(&reason).Validate(required),
			huh.NewConfirm().Title("Confirmer l'annulation ?").
				Affirmative("Oui, annuler").Negative("Non").Value(&confirmed),
		))
	}
	f.submit = func() tea.Cmd {
		if !confirmed {
			return func() tea.Msg { return doneMsg{toast: "Annulation abandonnée.", next: back} }
		}
		r := strings.TrimSpace(reason)
		return call(func(ctx context.Context) tea.Msg {
			ord, err := s.API.CancelOrder(ctx, order.BusinessID, r)
			if err != nil {
				return failed(err)
			}
			return doneMsg{toast: "Commande " + ord.BusinessID + " annulée.", next: back}
		})
	}
	return f
}
