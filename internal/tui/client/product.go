package client

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/pajro/pgo/internal/domain"
)

// productScreen affiche la fiche d'un produit dans un viewport défilant.
type productScreen struct {
	sess    *Session
	product domain.Product
	back    Screen
	vp      viewport.Model
}

func newProductScreen(s *Session, p domain.Product, back Screen) *productScreen {
	ps := &productScreen{sess: s, product: p, back: back}
	ps.vp = viewport.New(ps.width(), ps.height())
	ps.vp.SetContent(ps.content())
	return ps
}

func (p *productScreen) width() int {
	if p.sess.Width <= 0 {
		return 76
	}
	return min(p.sess.Width-4, 90)
}

func (p *productScreen) height() int { return max(6, p.sess.Height-10) }

func (p *productScreen) Title() string { return " · " + p.product.Name }

func (p *productScreen) Init() tea.Cmd { return nil }

func (p *productScreen) content() string {
	st := p.sess.Styles
	th := p.sess.Theme
	pr := p.product
	stock := th.Success.Render(fmt.Sprintf("%d en stock", pr.Stock))
	if pr.Stock == 0 {
		stock = th.Warning.Render("rupture de stock")
	}
	lines := []string{
		th.Title.Render(pr.Name),
		st.Muted.Render(pr.BusinessID + " · " + pr.Category),
		"",
		th.Label.Render("Prix TTC : ") + st.Total.Render(euro(pr.PriceTTC)),
		th.Label.Render("Prix HT  : ") + euro(pr.PriceHTC) + st.Muted.Render(fmt.Sprintf("  (TVA %.0f %%)", domain.VATRate*100)),
		th.Label.Render("Stock    : ") + stock,
		"",
		th.Label.Render("Description"),
		lipgloss.NewStyle().Width(p.width() - 2).Render(strings.TrimSpace(pr.Description)),
	}
	return strings.Join(lines, "\n")
}

func (p *productScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.vp.Width, p.vp.Height = p.width(), p.height()
		p.vp.SetContent(p.content())
		return p, nil
	case tea.KeyMsg:
		switch {
		case key.Matches(msg, keyBack):
			return p, navigate(p.back)
		case key.Matches(msg, keyAdd):
			if !p.sess.LoggedIn() {
				return p, func() tea.Msg { return failed(errNotLoggedIn) }
			}
			return p, navigate(newQuantityScreen(p.sess, p.product, p))
		}
	}
	var cmd tea.Cmd
	p.vp, cmd = p.vp.Update(msg)
	return p, cmd
}

func (p *productScreen) View() string { return p.vp.View() }

func (p *productScreen) Keys() []key.Binding {
	return []key.Binding{keyUp, keyDown, keyAdd, keyBack}
}
