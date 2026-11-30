package httpapi

import (
	"errors"
	"net/http"

	"github.com/pajro/pgo/internal/domain"
)

// errorBody est le format unique des erreurs de l'API :
//
//	{"error":{"code":"CART_EMPTY","message":"le panier est vide"}}
type errorBody struct {
	Error apiError `json:"error"`
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Field   string `json:"field,omitempty"`
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorBody{Error: apiError{Code: code, Message: message}})
}

// errorMapping associe chaque erreur métier à un code HTTP et un code JSON.
var errorMapping = []struct {
	err    error
	status int
	code   string
}{
	{domain.ErrNotFound, http.StatusNotFound, "NOT_FOUND"},
	{domain.ErrEmailTaken, http.StatusConflict, "EMAIL_TAKEN"},
	{domain.ErrConflict, http.StatusConflict, "CONFLICT"},
	{domain.ErrInvalidCredentials, http.StatusUnauthorized, "INVALID_CREDENTIALS"},
	{domain.ErrUnauthorized, http.StatusUnauthorized, "UNAUTHORIZED"},
	{domain.ErrNotConfirmed, http.StatusForbidden, "ACCOUNT_NOT_CONFIRMED"},
	{domain.ErrForbidden, http.StatusForbidden, "FORBIDDEN"},
	{domain.ErrInvalidCode, http.StatusBadRequest, "INVALID_CODE"},
	{domain.ErrReasonRequired, http.StatusBadRequest, "REASON_REQUIRED"},
	{domain.ErrCartEmpty, http.StatusUnprocessableEntity, "CART_EMPTY"},
	{domain.ErrInvalidTransition, http.StatusUnprocessableEntity, "INVALID_TRANSITION"},
	{domain.ErrPaymentRefused, http.StatusUnprocessableEntity, "PAYMENT_REFUSED"},
	{domain.ErrInsufficientFunds, http.StatusUnprocessableEntity, "INSUFFICIENT_FUNDS"},
}

// writeDomainError traduit une erreur renvoyée par le store ou les règles
// métier. Toute erreur inconnue devient un 500 dont le détail est journalisé
// mais jamais renvoyé au client.
func (s *Server) writeDomainError(w http.ResponseWriter, r *http.Request, err error) {
	var verr *domain.ValidationError
	if errors.As(err, &verr) {
		writeJSON(w, http.StatusBadRequest, errorBody{Error: apiError{
			Code: "VALIDATION_ERROR", Message: verr.Error(), Field: verr.Field,
		}})
		return
	}
	for _, m := range errorMapping {
		if errors.Is(err, m.err) {
			writeError(w, m.status, m.code, m.err.Error())
			return
		}
	}
	s.Logger.Error("erreur interne", "méthode", r.Method, "chemin", r.URL.Path, "erreur", err)
	writeError(w, http.StatusInternalServerError, "INTERNAL", "erreur interne du serveur")
}
