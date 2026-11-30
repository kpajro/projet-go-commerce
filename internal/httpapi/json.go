package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/pajro/pgo/internal/domain"
)

// maxBodyBytes limite la taille des corps JSON acceptés (1 Mio).
const maxBodyBytes = 1 << 20

// writeJSON encode payload en JSON avec le code HTTP donné.
func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if payload != nil {
		_ = json.NewEncoder(w).Encode(payload)
	}
}

// decodeJSON lit le corps de la requête dans dst. Un corps vide, mal formé ou
// trop gros donne une ValidationError (→ 400).
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		switch {
		case errors.Is(err, io.EOF):
			return domain.Invalid("", "corps JSON attendu")
		case errors.As(err, &maxErr):
			return domain.Invalid("", "corps de requête trop volumineux")
		default:
			return domain.Invalid("", "JSON invalide : "+err.Error())
		}
	}
	return nil
}

// queryFloat lit un paramètre décimal optionnel (nil s'il est absent).
func queryFloat(r *http.Request, key string) (*float64, error) {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return nil, nil
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return nil, domain.Invalid(key, "nombre attendu")
	}
	return &v, nil
}

// queryInt lit un paramètre entier optionnel (0 s'il est absent).
func queryInt(r *http.Request, key string) (int, error) {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return 0, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return 0, domain.Invalid(key, "entier attendu")
	}
	return v, nil
}
