package admin

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"

	"github.com/pajro/pgo/internal/apiclient"
	"github.com/pajro/pgo/internal/domain"
)

func init() {
	registerHomeEntry(homeEntry{order: 10, label: "Commandes", open: func(s *Session) Screen { return newOrdersScreen(s) }})
}

var (
	keyStatus = key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "changer le statut"))
	keyFilter = key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "filtrer par statut"))
)

type ordersMsg []domain.Order

// ordersScreen liste toutes les commandes, avec filtre par statut.
type ordersScreen struct {
	sess   *Session
	table  table.Model
	orders []domain.Order
	filter domain.OrderStatus // "" = toutes
	loaded bool
}

func newOrdersScreen(s *Session) *ordersScreen {
	return &ordersScreen{sess: s, table: newTable([]table.Column{
		{Title: "Commande", Width: 11}, {Title: "Client", Width: 26}, {Title: "Date", Width: 16},
		{Title: "Statut", Width: 22}, {Title: "Total TTC", Width: 13},
	}, s.Height-12)}
}

func (o *ordersScreen) Title() string { return " · Commandes" }

func (o *ordersScreen) Init() tea.Cmd {
	o.sess.Busy = true
	filter := o.filter
	return call(func(ctx context.Context) tea.Msg {
		list, err := o.sess.API.AdminOrders(ctx, filter)
		if err != nil {
			return failed(err)
		}
		return ordersMsg(list)
	})
}

// nextFilter fait défiler le filtre : toutes → pending → paid → … → toutes.
func (o *ordersScreen) nextFilter() {
	if o.filter == "" {
		o.filter = domain.AllStatuses[0]
		return
	}
	for i, st := range domain.AllStatuses {
		if st == o.filter {
			if i+1 < len(domain.AllStatuses) {
				o.filter = domain.AllStatuses[i+1]
			} else {
				o.filter = ""
			}
			return
		}
	}
}

func (o *ordersScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case ordersMsg:
		o.sess.Busy, o.loaded, o.orders = false, true, msg
		rows := make([]table.Row, 0, len(msg))
		for _, ord := range msg {
			rows = append(rows, table.Row{ord.BusinessID, truncate(ord.UserEmail, 26),
				ord.CreatedAt.Local().Format("02/01/2006 15:04"), ord.Status.Label(), euro(ord.TotalTTC)})
		}
		o.table.SetRows(rows)
		if o.table.Cursor() >= len(rows) {
			o.table.SetCursor(max(0, len(rows)-1))
		}
		return o, nil
	case errMsg:
		o.sess.Busy = false
		return o, nil
	case tea.WindowSizeMsg:
		o.table.SetHeight(max(4, o.sess.Height-12))
		return o, nil
	case tea.KeyMsg:
		i := o.table.Cursor()
		has := i >= 0 && i < len(o.orders)
		switch {
		case key.Matches(msg, keyBack):
			return o, navigate(newHomeScreen(o.sess))
		case key.Matches(msg, keyReload):
			return o, o.Init()
		case key.Matches(msg, keyFilter):
			o.nextFilter()
			return o, o.Init()
		case key.Matches(msg, keyNew):
			return o, navigate(newOrderCreateLoader(o.sess, o))
		case key.Matches(msg, keyEnter) && has:
			return o, navigate(newOrderScreen(o.sess, o.orders[i].BusinessID, o))
		case key.Matches(msg, keyStatus) && has:
			return o, navigate(newStatusScreen(o.sess, o.orders[i], o))
		}
	}
	var cmd tea.Cmd
	o.table, cmd = o.table.Update(msg)
	return o, cmd
}

func (o *ordersScreen) View() string {
	st := o.sess.Styles
	label := "toutes"
	if o.filter != "" {
		label = o.filter.Label()
	}
	head := st.Muted.Render("Filtre : " + label)
	if !o.loaded {
		return head + "\n\n" + st.Muted.Render("Chargement…")
	}
	if len(o.orders) == 0 {
		return head + "\n\nAucune commande."
	}
	return head + "\n\n" + o.table.View() + "\n" + st.Muted.Render(fmt.Sprintf("%d commande(s)", len(o.orders)))
}

func (o *ordersScreen) Keys() []key.Binding {
	return []key.Binding{keyUp, keyDown, keyEnter, keyStatus, keyNew, keyFilter, keyReload, keyBack}
}

// ---------- détail ----------

type orderMsg struct{ order domain.Order }

type orderScreen struct {
	sess   *Session
	ref    string
	back   *ordersScreen
	order  domain.Order
	loaded bool
	vp     viewport.Model
}

func newOrderScreen(s *Session, ref string, back *ordersScreen) *orderScreen {
	return &orderScreen{sess: s, ref: ref, back: back,
		vp: viewport.New(max(40, min(s.Width-4, 90)), max(6, s.Height-10))}
}

func (o *orderScreen) Title() string { return " · Commande " + o.ref }

func (o *orderScreen) Init() tea.Cmd {
	o.sess.Busy = true
	return call(func(ctx context.Context) tea.Msg {
		ord, err := o.sess.API.AdminOrder(ctx, o.ref)
		if err != nil {
			return failed(err)
		}
		return orderMsg{ord}
	})
}

func (o *orderScreen) content() string {
	st, th, ord := o.sess.Styles, o.sess.Theme, o.order
	var b strings.Builder
	b.WriteString(th.Title.Render(ord.BusinessID) + "  " + st.StatusBadge(ord.Status) + "\n")
	b.WriteString(st.Muted.Render(fmt.Sprintf("Client : %s (#%d) · passée le %s · mise à jour le %s",
		ord.UserEmail, ord.UserID, ord.CreatedAt.Local().Format("02/01/2006 15:04"),
		ord.UpdatedAt.Local().Format("02/01/2006 15:04"))) + "\n")
	if ord.CancellationReason != "" {
		b.WriteString(th.Error.Render("Raison de l'annulation : "+ord.CancellationReason) + "\n")
	}
	b.WriteString("\n")
	for _, it := range ord.Items {
		b.WriteString(fmt.Sprintf("  %-11s %-28s × %-3d %12s\n", it.BusinessID, truncate(it.ProductName, 28), it.Quantity, euro(it.LineTTC)))
	}
	b.WriteString(fmt.Sprintf("\n  Total HT : %s\n", euro(ord.TotalHTC)))
	b.WriteString("  " + st.Total.Render("Total TTC : "+euro(ord.TotalTTC)) + "\n")
	if p := ord.Payment; p != nil {
		b.WriteString(fmt.Sprintf("\n  Dernier paiement : %s — %s •••• %s, %s\n", p.Status, p.CardBrand, p.CardLast4, euro(p.AmountTTC)))
	}
	return b.String()
}

func (o *orderScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case orderMsg:
		o.sess.Busy, o.loaded, o.order = false, true, msg.order
		o.vp.SetContent(o.content())
		return o, nil
	case errMsg:
		o.sess.Busy = false
		return o, nil
	case tea.KeyMsg:
		switch {
		case key.Matches(msg, keyBack):
			return o, navigate(o.back)
		case key.Matches(msg, keyReload):
			return o, o.Init()
		case key.Matches(msg, keyStatus) && o.loaded:
			return o, navigate(newStatusScreen(o.sess, o.order, o.back))
		}
	}
	var cmd tea.Cmd
	o.vp, cmd = o.vp.Update(msg)
	return o, cmd
}

func (o *orderScreen) View() string {
	if !o.loaded {
		return o.sess.Styles.Muted.Render("Chargement…")
	}
	return o.vp.View()
}

func (o *orderScreen) Keys() []key.Binding {
	return []key.Binding{keyUp, keyDown, keyStatus, keyReload, keyBack}
}

// ---------- changement de statut ----------

// newStatusScreen ne propose que les transitions autorisées par la machine à statuts.
func newStatusScreen(s *Session, ord domain.Order, back *ordersScreen) Screen {
	var options []huh.Option[domain.OrderStatus]
	for _, st := range domain.AllStatuses {
		if ord.Status.CanTransitionTo(st) {
			options = append(options, huh.NewOption(st.Label(), st))
		}
	}
	backFn := func(*Session) Screen { return back }
	if len(options) == 0 {
		return confirmScreen(s, "Statut", fmt.Sprintf("%s est « %s » : aucun changement possible. Revenir ?",
			ord.BusinessID, ord.Status.Label()), backFn, func() tea.Cmd {
			return func() tea.Msg { return doneMsg{next: backFn} }
		})
	}

	next := options[0].Value
	var reason string
	f := &formScreen{sess: s, title: "Statut de " + ord.BusinessID, back: backFn,
		intro: "Statut actuel : " + ord.Status.Label() + " · client " + ord.UserEmail}
	f.build = func() *huh.Form {
		return newForm(
			huh.NewGroup(huh.NewSelect[domain.OrderStatus]().Title("Nouveau statut").Options(options...).Value(&next)),
			huh.NewGroup(huh.NewText().Title("Raison de l'annulation").CharLimit(300).Value(&reason).Validate(required)).
				WithHideFunc(func() bool { return next != domain.StatusCancelled }),
		)
	}
	f.submit = func() tea.Cmd {
		st, r := next, strings.TrimSpace(reason)
		if st != domain.StatusCancelled {
			r = ""
		}
		return call(func(ctx context.Context) tea.Msg {
			updated, err := s.API.AdminSetOrderStatus(ctx, ord.BusinessID, st, r)
			if err != nil {
				return failed(err)
			}
			return doneMsg{toast: fmt.Sprintf("%s : %s → %s", updated.BusinessID, ord.Status.Label(), updated.Status.Label()), next: backFn}
		})
	}
	return f
}

// ---------- création d'une commande pour un client ----------

// orderCreateLoader charge clients et produits, puis ouvre le formulaire.
type orderCreateLoader struct {
	sess *Session
	back *ordersScreen
}

func newOrderCreateLoader(s *Session, back *ordersScreen) *orderCreateLoader {
	return &orderCreateLoader{sess: s, back: back}
}

func (l *orderCreateLoader) Title() string { return " · Nouvelle commande" }

func (l *orderCreateLoader) Init() tea.Cmd {
	l.sess.Busy = true
	return call(func(ctx context.Context) tea.Msg {
		users, err := l.sess.API.AdminUsers(ctx)
		if err != nil {
			return failed(err)
		}
		page, err := l.sess.API.SearchProducts(ctx, domain.ProductFilter{Limit: domain.MaxPageSize, Sort: domain.SortName})
		if err != nil {
			return failed(err)
		}
		return doneMsg{next: func(s *Session) Screen { return newOrderCreateScreen(s, users, page.Items, l.back) }}
	})
}

func (l *orderCreateLoader) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case errMsg:
		return l, navigate(l.back)
	case tea.KeyMsg:
		if key.Matches(msg, keyBack) {
			return l, navigate(l.back)
		}
	}
	return l, nil
}

func (l *orderCreateLoader) View() string {
	return l.sess.Styles.Muted.Render("Chargement des clients et des produits…")
}

func (l *orderCreateLoader) Keys() []key.Binding { return []key.Binding{keyBack} }

var errNoProduct = errors.New("choisissez au moins un produit")

// newOrderCreateScreen : étape 1, choix du client et des produits.
func newOrderCreateScreen(s *Session, users []domain.User, products []domain.Product, back *ordersScreen) Screen {
	var userID int64
	var chosen []string
	backFn := func(*Session) Screen { return back }

	userOpts := []huh.Option[int64]{}
	for _, u := range users {
		if u.Role == domain.RoleClient {
			userOpts = append(userOpts, huh.NewOption(fmt.Sprintf("%s (#%d)", u.Email, u.ID), u.ID))
		}
	}
	productOpts := []huh.Option[string]{}
	byRef := map[string]domain.Product{}
	for _, p := range products {
		byRef[p.BusinessID] = p
		productOpts = append(productOpts, huh.NewOption(fmt.Sprintf("%s · %s · %s TTC", p.BusinessID, truncate(p.Name, 30), euro(p.PriceTTC)), p.BusinessID))
	}
	if len(userOpts) == 0 || len(productOpts) == 0 {
		return confirmScreen(s, "Nouvelle commande", "Il faut au moins un client et un produit. Revenir ?", backFn,
			func() tea.Cmd { return func() tea.Msg { return doneMsg{next: backFn} } })
	}

	f := &formScreen{sess: s, title: "Nouvelle commande (1/2)", back: backFn,
		intro: "La commande sera créée « en attente » : le client la paiera depuis son application."}
	f.build = func() *huh.Form {
		return newForm(huh.NewGroup(
			huh.NewSelect[int64]().Title("Client").Options(userOpts...).Value(&userID).Height(8),
			huh.NewMultiSelect[string]().Title("Produits").Description("espace pour cocher, / pour filtrer").
				Options(productOpts...).Value(&chosen).Height(12).
				Validate(func(v []string) error {
					if len(v) == 0 {
						return errNoProduct
					}
					return nil
				}),
		))
	}
	f.submit = func() tea.Cmd {
		uid, refs := userID, append([]string{}, chosen...)
		var email string
		for _, u := range users {
			if u.ID == uid {
				email = u.Email
			}
		}
		return func() tea.Msg {
			return doneMsg{next: func(s *Session) Screen {
				return newOrderQuantitiesScreen(s, uid, email, refs, byRef, back)
			}}
		}
	}
	return f
}

// newOrderQuantitiesScreen : étape 2, une quantité par produit choisi.
func newOrderQuantitiesScreen(s *Session, userID int64, email string, refs []string, byRef map[string]domain.Product, back *ordersScreen) Screen {
	qty := make([]string, len(refs))
	backFn := func(*Session) Screen { return back }
	f := &formScreen{sess: s, title: "Nouvelle commande (2/2)", back: backFn, intro: "Client : " + email}
	f.build = func() *huh.Form {
		fields := make([]huh.Field, 0, len(refs))
		for i, ref := range refs {
			if qty[i] == "" {
				qty[i] = "1"
			}
			fields = append(fields, huh.NewInput().
				Title(fmt.Sprintf("%s · %s", ref, truncate(byRef[ref].Name, 34))).
				CharLimit(2).Value(&qty[i]).
				Validate(func(v string) error {
					n, err := strconv.Atoi(strings.TrimSpace(v))
					if err != nil {
						return errors.New("nombre attendu")
					}
					return domain.ValidateQuantity(n)
				}))
		}
		return newForm(huh.NewGroup(fields...))
	}
	f.submit = func() tea.Cmd {
		lines := make([]apiclient.AdminOrderLine, len(refs))
		for i, ref := range refs {
			n, _ := strconv.Atoi(strings.TrimSpace(qty[i]))
			lines[i] = apiclient.AdminOrderLine{ProductID: ref, Quantity: n}
		}
		return call(func(ctx context.Context) tea.Msg {
			o, err := s.API.AdminCreateOrder(ctx, userID, lines)
			if err != nil {
				return failed(err)
			}
			return doneMsg{
				toast: fmt.Sprintf("Commande %s créée pour %s (%s TTC).", o.BusinessID, o.UserEmail, euro(o.TotalTTC)),
				next:  backFn,
			}
		})
	}
	return f
}
