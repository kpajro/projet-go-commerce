package apiclient

import (
	"context"
	"net/http"
	"strconv"

	"github.com/pajro/pgo/internal/domain"
)

func userPath(id int64) string { return "/api/v1/admin/users/" + strconv.FormatInt(id, 10) }

// AdminUsers liste tous les comptes.
func (c *Client) AdminUsers(ctx context.Context) ([]domain.User, error) {
	var out []domain.User
	err := c.do(ctx, http.MethodGet, "/api/v1/admin/users", nil, nil, &out)
	return out, err
}

// AdminCreateUser crée un compte avec le rôle et l'état de confirmation choisis.
func (c *Client) AdminCreateUser(ctx context.Context, email, password string, role domain.Role, confirmed bool) (domain.User, error) {
	var out domain.User
	err := c.do(ctx, http.MethodPost, "/api/v1/admin/users", nil, map[string]any{
		"email": email, "password": password, "role": role, "is_confirmed": confirmed,
	}, &out)
	return out, err
}

// AdminUpdateUser modifie l'email et/ou le rôle (nil = inchangé).
func (c *Client) AdminUpdateUser(ctx context.Context, id int64, email *string, role *domain.Role) (domain.User, error) {
	body := map[string]any{}
	if email != nil {
		body["email"] = *email
	}
	if role != nil {
		body["role"] = *role
	}
	var out domain.User
	err := c.do(ctx, http.MethodPatch, userPath(id), nil, body, &out)
	return out, err
}

// AdminDeleteUser supprime un compte (refusé s'il a des commandes).
func (c *Client) AdminDeleteUser(ctx context.Context, id int64) error {
	return c.do(ctx, http.MethodDelete, userPath(id), nil, nil, nil)
}

// AdminConfirmUser confirme un compte sans code.
func (c *Client) AdminConfirmUser(ctx context.Context, id int64) (domain.User, error) {
	var out domain.User
	err := c.do(ctx, http.MethodPost, userPath(id)+"/confirm", nil, nil, &out)
	return out, err
}
