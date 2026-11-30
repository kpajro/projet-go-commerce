// Package apiclient est le client HTTP typé de l'API /api/v1, partagé par
// les applications client et admin. Les TUI ne parlent jamais à la base :
// tout passe par ce package (net/http uniquement).
//
// Organisation : client.go (socle) + un fichier par domaine
// (auth.go, catalog.go, cart.go, orders.go : RETR0 ; admin_*.go : kpajro).
package apiclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// DefaultTimeout est le délai maximal d'une requête.
const DefaultTimeout = 10 * time.Second

// Client appelle l'API. Il est sûr pour un usage concurrent (les tea.Cmd
// s'exécutent dans des goroutines).
type Client struct {
	baseURL string
	http    *http.Client

	mu    sync.RWMutex
	token string
}

// New crée un client pour l'API à l'adresse baseURL (ex. http://localhost:8080).
func New(baseURL string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    &http.Client{Timeout: DefaultTimeout},
	}
}

// BaseURL renvoie l'adresse de l'API.
func (c *Client) BaseURL() string { return c.baseURL }

// SetToken mémorise le jeton de session (vide = déconnexion).
func (c *Client) SetToken(token string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.token = token
}

// Token renvoie le jeton de session courant.
func (c *Client) Token() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.token
}

// APIError est une erreur renvoyée par le serveur ({"error":{code,message}}).
type APIError struct {
	Status  int
	Code    string
	Message string
	Field   string
}

func (e *APIError) Error() string { return e.Message }

// IsCode indique si err est une APIError avec ce code (ex. "CART_EMPTY").
func IsCode(err error, code string) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Code == code
}

// ErrUnreachable signale que le serveur ne répond pas (arrêté, réseau…).
var ErrUnreachable = errors.New("serveur injoignable : vérifiez qu'il est démarré")

// do envoie une requête JSON et décode la réponse dans out (si non nil).
func (c *Client) do(ctx context.Context, method, path string, query url.Values, body, out any) error {
	u := c.baseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}

	var reader io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("apiclient: encodage impossible: %w", err)
		}
		reader = bytes.NewReader(buf)
	}

	req, err := http.NewRequestWithContext(ctx, method, u, reader)
	if err != nil {
		return fmt.Errorf("apiclient: requête invalide: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if tok := c.Token(); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w (%v)", ErrUnreachable, err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("apiclient: lecture de la réponse impossible: %w", err)
	}

	if resp.StatusCode >= 400 {
		var e struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
				Field   string `json:"field"`
			} `json:"error"`
		}
		if json.Unmarshal(data, &e) == nil && e.Error.Message != "" {
			return &APIError{Status: resp.StatusCode, Code: e.Error.Code, Message: e.Error.Message, Field: e.Error.Field}
		}
		return &APIError{Status: resp.StatusCode, Code: "HTTP_ERROR", Message: fmt.Sprintf("erreur HTTP %d", resp.StatusCode)}
	}

	if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("apiclient: réponse illisible: %w", err)
		}
	}
	return nil
}

// Health interroge /healthz et renvoie le statut ("ok" si tout va bien).
func (c *Client) Health(ctx context.Context) (string, error) {
	var out struct {
		Status string `json:"status"`
	}
	err := c.do(ctx, http.MethodGet, "/healthz", nil, nil, &out)
	return out.Status, err
}

// Version renvoie la version de l'API.
func (c *Client) Version(ctx context.Context) (string, error) {
	var out struct {
		Version string `json:"version"`
	}
	err := c.do(ctx, http.MethodGet, "/api/v1/version", nil, nil, &out)
	return out.Version, err
}
