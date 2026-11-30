package httpapi

import "net/http"

// registerAdminRoutes enregistre les routes /api/v1/admin/* (F6, F7, F8).
// Propriétaire : kpajro. Chaque route admin passe par s.requireAdmin, par exemple :
//
//	mux.HandleFunc("GET /api/v1/admin/orders", s.requireAdmin(s.handleAdminListOrders))
//
// Le store des commandes (s.Orders) expose déjà CreateOrder, AllOrders,
// OrderByRef et UpdateOrderStatus (voir internal/store/store.go).
func (s *Server) registerAdminRoutes(mux *http.ServeMux) {}
