package admin

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"

	"github.com/pajro/pgo/internal/domain"
)

func init() {
	registerHomeEntry(homeEntry{order: 30, label: "Produits", open: func(s *Session) Screen { return newProductsScreen(s) }})
}

var (
	keySearch = key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "rechercher"))
	keyNext   = key.NewBinding(key.WithKeys("right"), key.WithHelp("←/→", "pages"))
	keyPrev   = key.NewBinding(key.WithKeys("left"))
)

const adminPageSize = 50

type productsMsg struct {
	seq  int
	page domain.ProductPage
}

type searchTickMsg struct{ typing int }

// productsScreen liste le catalogue avec recherche, création, modification
// et suppression.
type productsScreen struct {
	sess      *Session
	table     table.Model
	search    textinput.Model
	searching bool
	typing    int
	seq       int
	filter    domain.ProductFilter
	page      domain.ProductPage
	loaded    bool
}

func newProductsScreen(s *Session) *productsScreen {
	in := textinput.New()
	in.Prompt = "Rechercher : "
	in.Placeholder = "nom ou description…"
	p := &productsScreen{
		sess:   s,
		search: in,
		filter: domain.ProductFilter{Limit: adminPageSize, Sort: domain.SortNewest, Page: 1},
		table: newTable([]table.Column{
			{Title: "Référence", Width: 11}, {Title: "Produit", Width: 30}, {Title: "Catégorie", Width: 14},
			{Title: "Prix HT", Width: 12}, {Title: "Prix TTC", Width: 12}, {Title: "Stock", Width: 6},
		}, s.Height-14),
	}
	return p
}

func (p *productsScreen) Title() string { return " · Produits" }

func (p *productsScreen) Init() tea.Cmd { return p.load() }

func (p *productsScreen) load() tea.Cmd {
	p.seq++
	seq, f := p.seq, p.filter
	p.sess.Busy = true
	return call(func(ctx context.Context) tea.Msg {
		page, err := p.sess.API.SearchProducts(ctx, f)
		if err != nil {
			return failed(err)
		}
		return productsMsg{seq, page}
	})
}

func (p *productsScreen) selected() (domain.Product, bool) {
	i := p.table.Cursor()
	if i < 0 || i >= len(p.page.Items) {
		return domain.Product{}, false
	}
	return p.page.Items[i], true
}

func (p *productsScreen) lastPage() int {
	if p.page.Total == 0 {
		return 1
	}
	return (p.page.Total + p.page.Limit - 1) / p.page.Limit
}

func (p *productsScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case productsMsg:
		if msg.seq != p.seq {
			return p, nil
		}
		p.sess.Busy, p.loaded, p.page = false, true, msg.page
		rows := make([]table.Row, 0, len(msg.page.Items))
		for _, pr := range msg.page.Items {
			rows = append(rows, table.Row{pr.BusinessID, truncate(pr.Name, 30), truncate(pr.Category, 14),
				euro(pr.PriceHTC), euro(pr.PriceTTC), strconv.Itoa(pr.Stock)})
		}
		p.table.SetRows(rows)
		if p.table.Cursor() >= len(rows) {
			p.table.SetCursor(max(0, len(rows)-1))
		}
		return p, nil
	case errMsg:
		p.sess.Busy = false
		return p, nil
	case tea.WindowSizeMsg:
		p.table.SetHeight(max(4, p.sess.Height-14))
		return p, nil
	case searchTickMsg:
		if msg.typing == p.typing {
			p.filter.Query, p.filter.Page = strings.TrimSpace(p.search.Value()), 1
			return p, p.load()
		}
		return p, nil
	case tea.KeyMsg:
		if p.searching {
			switch msg.String() {
			case "esc", "enter", "down", "tab":
				p.searching = false
				p.search.Blur()
				p.table.Focus()
				return p, nil
			}
			before := p.search.Value()
			var cmd tea.Cmd
			p.search, cmd = p.search.Update(msg)
			if p.search.Value() != before {
				p.typing++
				t := p.typing
				cmd = tea.Batch(cmd, tea.Tick(300*time.Millisecond, func(time.Time) tea.Msg { return searchTickMsg{t} }))
			}
			return p, cmd
		}
		pr, has := p.selected()
		switch {
		case key.Matches(msg, keyBack):
			return p, navigate(newHomeScreen(p.sess))
		case key.Matches(msg, keyReload):
			return p, p.load()
		case key.Matches(msg, keySearch):
			p.searching = true
			p.table.Blur()
			return p, p.search.Focus()
		case key.Matches(msg, keyNext):
			if p.filter.Page < p.lastPage() {
				p.filter.Page++
				return p, p.load()
			}
			return p, nil
		case key.Matches(msg, keyPrev):
			if p.filter.Page > 1 {
				p.filter.Page--
				return p, p.load()
			}
			return p, nil
		case key.Matches(msg, keyNew):
			return p, navigate(newProductFormScreen(p.sess, nil, p))
		case key.Matches(msg, keyEdit) && has:
			return p, navigate(newProductFormScreen(p.sess, &pr, p))
		case key.Matches(msg, keyDelete) && has:
			return p, navigate(confirmScreen(p.sess, "Supprimer un produit",
				fmt.Sprintf("Supprimer « %s » (%s) ? Les commandes passées garderont leur copie.", pr.Name, pr.BusinessID),
				func(*Session) Screen { return p },
				func() tea.Cmd {
					return call(func(ctx context.Context) tea.Msg {
						if err := p.sess.API.AdminDeleteProduct(ctx, pr.BusinessID); err != nil {
							return failed(err)
						}
						return doneMsg{toast: "Produit " + pr.BusinessID + " supprimé.", next: func(*Session) Screen { return p }}
					})
				}))
		}
	}
	var cmd tea.Cmd
	p.table, cmd = p.table.Update(msg)
	return p, cmd
}

func (p *productsScreen) View() string {
	st := p.sess.Styles
	var b strings.Builder
	b.WriteString(p.search.View() + "\n\n")
	if p.loaded && p.page.Total == 0 {
		b.WriteString(st.Muted.Render("Aucun produit. Appuyez sur « n » pour en créer un."))
		return b.String()
	}
	b.WriteString(p.table.View() + "\n")
	b.WriteString(st.Muted.Render(fmt.Sprintf("Page %d/%d · %d produit(s)", p.filter.Page, p.lastPage(), p.page.Total)))
	return b.String()
}

func (p *productsScreen) Keys() []key.Binding {
	if p.searching {
		return []key.Binding{keyBack}
	}
	return []key.Binding{keyUp, keyDown, keyNew, keyEdit, keyDelete, keySearch, keyNext, keyReload, keyBack}
}

// ---------- formulaire produit ----------

func parsePrice(v string) (float64, error) {
	f, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(v), ",", "."), 64)
	if err != nil || f < 0 {
		return 0, errors.New("montant positif attendu (ex. 19,99)")
	}
	return f, nil
}

func parseStock(v string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n < 0 {
		return 0, errors.New("entier positif attendu")
	}
	return n, nil
}

// newProductFormScreen crée (existing == nil) ou modifie un produit.
func newProductFormScreen(s *Session, existing *domain.Product, back *productsScreen) Screen {
	var name, desc, cat, price, stock string
	title := "Nouveau produit"
	if existing != nil {
		title = "Modifier " + existing.BusinessID
		name, desc, cat = existing.Name, existing.Description, existing.Category
		price = strconv.FormatFloat(existing.PriceHTC, 'f', 2, 64)
		stock = strconv.Itoa(existing.Stock)
	} else {
		stock = "0"
	}
	f := &formScreen{sess: s, title: title, back: func(*Session) Screen { return back },
		intro: "Le prix TTC est calculé automatiquement (TVA 20 %)."}
	f.build = func() *huh.Form {
		return newForm(huh.NewGroup(
			huh.NewInput().Title("Nom").CharLimit(120).Value(&name).Validate(required),
			huh.NewText().Title("Description").CharLimit(2000).Lines(4).Value(&desc),
			huh.NewInput().Title("Catégorie").Placeholder("informatique").Value(&cat).Validate(required),
			huh.NewInput().Title("Prix HT (€)").Placeholder("19,99").Value(&price).
				Validate(func(v string) error { _, err := parsePrice(v); return err }),
			huh.NewInput().Title("Stock").Value(&stock).
				Validate(func(v string) error { _, err := parseStock(v); return err }),
		))
	}
	f.submit = func() tea.Cmd {
		pr, _ := parsePrice(price)
		st, _ := parseStock(stock)
		n, d, c := name, desc, cat
		patch := domain.ProductPatch{Name: &n, Description: &d, Category: &c, PriceHTC: &pr, Stock: &st}
		return call(func(ctx context.Context) tea.Msg {
			var out domain.Product
			var err error
			if existing == nil {
				out, err = s.API.AdminCreateProduct(ctx, patch)
			} else {
				out, err = s.API.AdminUpdateProduct(ctx, existing.BusinessID, patch)
			}
			if err != nil {
				return failed(err)
			}
			verb := "créé"
			if existing != nil {
				verb = "modifié"
			}
			return doneMsg{
				toast: fmt.Sprintf("Produit %s %s (%s TTC).", out.BusinessID, verb, euro(out.PriceTTC)),
				next:  func(*Session) Screen { return back },
			}
		})
	}
	return f
}
