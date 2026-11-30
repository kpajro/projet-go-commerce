package client

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"

	"github.com/pajro/pgo/internal/domain"
	"github.com/pajro/pgo/internal/tui/theme"
)

func init() {
	registerHomeEntry(homeEntry{order: 10, label: "Catalogue produits",
		open: func(s *Session) (Screen, tea.Cmd) { return newCatalogScreen(s), nil }})
}

// searchDebounce : délai entre la dernière frappe et l'envoi de la recherche.
const searchDebounce = 300 * time.Millisecond

var (
	keySearch  = key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "rechercher"))
	keyFilters = key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "filtres"))
	keyReset   = key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "effacer filtres"))
	keyNext    = key.NewBinding(key.WithKeys("right", "n"), key.WithHelp("→", "page suiv."))
	keyPrev    = key.NewBinding(key.WithKeys("left", "p"), key.WithHelp("←", "page préc."))
	keyDetail  = key.NewBinding(key.WithKeys("enter"), key.WithHelp("entrée", "détail"))
)

// catalogScreen : recherche « live » + tableau paginé des produits.
type catalogScreen struct {
	sess       *Session
	search     textinput.Model
	table      table.Model
	filter     domain.ProductFilter
	page       domain.ProductPage
	categories []string

	searching bool // le champ de recherche a le focus
	typing    int  // compteur de frappes, pour le debounce
	seq       int  // numéro de la dernière requête, pour ignorer les réponses périmées
	loaded    bool
	dirty     bool // les filtres ont changé : recharger à l'affichage
}

type productsMsg struct {
	seq  int
	page domain.ProductPage
}

type categoriesMsg []string

type searchTickMsg struct{ typing int }

func newCatalogScreen(s *Session) *catalogScreen {
	in := textinput.New()
	in.Placeholder = "nom ou description…"
	in.Prompt = "Rechercher : "
	in.CharLimit = 80

	t := table.New(
		table.WithColumns([]table.Column{
			{Title: "Référence", Width: 11},
			{Title: "Produit", Width: 30},
			{Title: "Catégorie", Width: 16},
			{Title: "Prix TTC", Width: 13},
			{Title: "Stock", Width: 6},
		}),
		table.WithFocused(true),
	)
	st := table.DefaultStyles()
	st.Header = st.Header.BorderStyle(lipgloss.NormalBorder()).BorderBottom(true).
		BorderForeground(theme.Muted).Bold(true)
	st.Selected = st.Selected.Foreground(theme.Accent).Bold(true)
	t.SetStyles(st)

	c := &catalogScreen{sess: s, search: in, table: t}
	c.filter.Normalize()
	c.resize()
	return c
}

func (c *catalogScreen) Title() string { return " · Catalogue" }

func (c *catalogScreen) Init() tea.Cmd {
	if c.loaded && !c.dirty {
		return nil
	}
	c.dirty = false
	cmds := []tea.Cmd{c.load()}
	if c.categories == nil {
		cmds = append(cmds, call(func(ctx context.Context) tea.Msg {
			cats, err := c.sess.API.Categories(ctx)
			if err != nil {
				return categoriesMsg{}
			}
			return categoriesMsg(cats)
		}))
	}
	return tea.Batch(cmds...)
}

// load lance la recherche avec les filtres courants.
func (c *catalogScreen) load() tea.Cmd {
	c.seq++
	seq, f := c.seq, c.filter
	c.sess.Busy = true
	return call(func(ctx context.Context) tea.Msg {
		page, err := c.sess.API.SearchProducts(ctx, f)
		if err != nil {
			return failed(err)
		}
		return productsMsg{seq: seq, page: page}
	})
}

func (c *catalogScreen) resize() {
	h := c.sess.Height - 14
	if h < 5 {
		h = 5
	}
	c.table.SetHeight(h)
}

func (c *catalogScreen) refreshRows() {
	rows := make([]table.Row, 0, len(c.page.Items))
	for _, p := range c.page.Items {
		rows = append(rows, table.Row{
			p.BusinessID, truncate(p.Name, 30), truncate(p.Category, 16), euro(p.PriceTTC), strconv.Itoa(p.Stock),
		})
	}
	c.table.SetRows(rows)
	if c.table.Cursor() >= len(rows) {
		c.table.SetCursor(0)
	}
}

// selected renvoie le produit sous le curseur.
func (c *catalogScreen) selected() (domain.Product, bool) {
	i := c.table.Cursor()
	if i < 0 || i >= len(c.page.Items) {
		return domain.Product{}, false
	}
	return c.page.Items[i], true
}

func (c *catalogScreen) lastPage() int {
	if c.page.Total == 0 || c.page.Limit == 0 {
		return 1
	}
	return (c.page.Total + c.page.Limit - 1) / c.page.Limit
}

func (c *catalogScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case productsMsg:
		if msg.seq != c.seq {
			return c, nil // réponse d'une ancienne recherche
		}
		c.sess.Busy = false
		c.loaded = true
		c.page = msg.page
		c.refreshRows()
		return c, nil

	case categoriesMsg:
		c.categories = msg
		return c, nil

	case errMsg:
		c.sess.Busy = false
		return c, nil

	case tea.WindowSizeMsg:
		c.resize()
		return c, nil

	case searchTickMsg:
		if msg.typing != c.typing {
			return c, nil // l'utilisateur a continué de taper
		}
		c.filter.Query = strings.TrimSpace(c.search.Value())
		c.filter.Page = 1
		return c, c.load()

	case tea.KeyMsg:
		if c.searching {
			return c.updateSearch(msg)
		}
		return c.updateTable(msg)
	}
	return c, nil
}

func (c *catalogScreen) updateSearch(msg tea.KeyMsg) (Screen, tea.Cmd) {
	switch msg.String() {
	case "esc", "enter", "down", "tab":
		c.searching = false
		c.search.Blur()
		c.table.Focus()
		return c, nil
	}
	before := c.search.Value()
	var cmd tea.Cmd
	c.search, cmd = c.search.Update(msg)
	if c.search.Value() == before {
		return c, cmd
	}
	c.typing++
	typing := c.typing
	return c, tea.Batch(cmd, tea.Tick(searchDebounce, func(time.Time) tea.Msg {
		return searchTickMsg{typing: typing}
	}))
}

func (c *catalogScreen) updateTable(msg tea.KeyMsg) (Screen, tea.Cmd) {
	switch {
	case key.Matches(msg, keyBack):
		return c, navigate(newHomeScreen(c.sess))
	case key.Matches(msg, keySearch):
		c.searching = true
		c.table.Blur()
		return c, c.search.Focus()
	case key.Matches(msg, keyFilters):
		return c, navigate(newFilterScreen(c.sess, c))
	case key.Matches(msg, keyReset):
		c.filter = domain.ProductFilter{}
		c.filter.Normalize()
		c.search.SetValue("")
		return c, c.load()
	case key.Matches(msg, keyNext):
		if c.filter.Page < c.lastPage() {
			c.filter.Page++
			return c, c.load()
		}
		return c, nil
	case key.Matches(msg, keyPrev):
		if c.filter.Page > 1 {
			c.filter.Page--
			return c, c.load()
		}
		return c, nil
	case key.Matches(msg, keyDetail):
		if p, ok := c.selected(); ok {
			return c, navigate(newProductScreen(c.sess, p, c))
		}
		return c, nil
	case key.Matches(msg, keyAdd):
		if p, ok := c.selected(); ok {
			return c, addToCart(c.sess, p, 1)
		}
		return c, nil
	}
	var cmd tea.Cmd
	c.table, cmd = c.table.Update(msg)
	return c, cmd
}

// filterSummary décrit les filtres actifs sur une ligne.
func (c *catalogScreen) filterSummary() string {
	var parts []string
	if c.filter.Category != "" {
		parts = append(parts, "catégorie : "+c.filter.Category)
	}
	switch {
	case c.filter.TTCMin != nil && c.filter.TTCMax != nil:
		parts = append(parts, fmt.Sprintf("TTC entre %s et %s", euro(*c.filter.TTCMin), euro(*c.filter.TTCMax)))
	case c.filter.TTCMin != nil:
		parts = append(parts, "TTC ≥ "+euro(*c.filter.TTCMin))
	case c.filter.TTCMax != nil:
		parts = append(parts, "TTC ≤ "+euro(*c.filter.TTCMax))
	}
	parts = append(parts, "tri : "+sortLabels[c.filter.Sort])
	return strings.Join(parts, " · ")
}

func (c *catalogScreen) View() string {
	st := c.sess.Styles
	var b strings.Builder
	b.WriteString(c.search.View() + "\n")
	b.WriteString(st.Muted.Render(c.filterSummary()) + "\n\n")

	if c.loaded && c.page.Total == 0 {
		b.WriteString(st.Muted.Render("Aucun produit ne correspond à votre recherche.") + "\n")
		return b.String()
	}
	b.WriteString(c.table.View() + "\n")
	b.WriteString(st.Muted.Render(fmt.Sprintf("Page %d/%d · %d produit(s)", c.filter.Page, c.lastPage(), c.page.Total)))
	return b.String()
}

func (c *catalogScreen) Keys() []key.Binding {
	if c.searching {
		return []key.Binding{
			key.NewBinding(key.WithKeys("enter"), key.WithHelp("entrée/échap", "aller à la liste")),
		}
	}
	return []key.Binding{keyUp, keyDown, keyDetail, keyAdd, keySearch, keyFilters, keyReset, keyPrev, keyNext, keyBack}
}

// ---------- filtres ----------

var sortLabels = map[string]string{
	domain.SortName:      "nom A→Z",
	domain.SortNameDesc:  "nom Z→A",
	domain.SortPrice:     "prix croissant",
	domain.SortPriceDesc: "prix décroissant",
	domain.SortNewest:    "nouveautés",
}

// parseOptionalPrice lit un prix saisi (« 12,5 » ou « 12.5 ») ; vide = nil.
func parseOptionalPrice(s string) (*float64, error) {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", "."))
	if s == "" {
		return nil, nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v < 0 {
		return nil, fmt.Errorf("montant invalide")
	}
	return &v, nil
}

func validatePrice(s string) error {
	_, err := parseOptionalPrice(s)
	return err
}

func priceString(p *float64) string {
	if p == nil {
		return ""
	}
	return strconv.FormatFloat(*p, 'f', -1, 64)
}

// newFilterScreen ouvre le formulaire des filtres ; à la validation, on
// revient au même catalogue avec les nouveaux filtres.
func newFilterScreen(s *Session, c *catalogScreen) Screen {
	category := c.filter.Category
	ttcMin, ttcMax := priceString(c.filter.TTCMin), priceString(c.filter.TTCMax)
	sortBy := c.filter.Sort

	f := &formScreen{sess: s, title: "Filtres", back: func(*Session) Screen { return c }}
	f.build = func() *huh.Form {
		cats := []huh.Option[string]{huh.NewOption("Toutes", "")}
		for _, cat := range c.categories {
			cats = append(cats, huh.NewOption(cat, cat))
		}
		sorts := []huh.Option[string]{}
		for _, k := range []string{domain.SortName, domain.SortNameDesc, domain.SortPrice, domain.SortPriceDesc, domain.SortNewest} {
			sorts = append(sorts, huh.NewOption(sortLabels[k], k))
		}
		return newForm(huh.NewGroup(
			huh.NewSelect[string]().Title("Catégorie").Options(cats...).Value(&category),
			huh.NewInput().Title("Prix TTC minimum (€)").Placeholder("vide = sans minimum").Value(&ttcMin).Validate(validatePrice),
			huh.NewInput().Title("Prix TTC maximum (€)").Placeholder("vide = sans maximum").Value(&ttcMax).Validate(validatePrice),
			huh.NewSelect[string]().Title("Trier par").Options(sorts...).Value(&sortBy),
		))
	}
	f.submit = func() tea.Cmd {
		return func() tea.Msg {
			return doneMsg{next: func(*Session) Screen {
				c.filter.Category = category
				c.filter.TTCMin, _ = parseOptionalPrice(ttcMin)
				c.filter.TTCMax, _ = parseOptionalPrice(ttcMax)
				c.filter.Sort = sortBy
				c.filter.Page = 1
				c.dirty = true
				return c
			}}
		}
	}
	return f
}
