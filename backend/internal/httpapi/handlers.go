package httpapi

import (
	"net/http"

	"stockflow/backend/internal/inventory"
)

func (s *Server) notFound(w http.ResponseWriter, what string) {
	writeErrorBody(w, http.StatusNotFound, errorBody{Code: inventory.CodeNotFound, Message: what + " not found"})
}

func (s *Server) listProducts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, err := s.svc.ListProducts(r.Context(), inventory.ListProductsParams{
		Search: q.Get("search"),
		Filter: q.Get("filter"),
		Page:   queryInt(r, "page", 1),
		Limit:  queryInt(r, "limit", 20),
	})
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) createProduct(w http.ResponseWriter, r *http.Request) {
	var req inventory.ProductRequest
	if !decode(w, r, &req) {
		return
	}
	p, err := s.svc.CreateProduct(r.Context(), req)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) getProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		s.notFound(w, "product")
		return
	}
	p, err := s.svc.GetProduct(r.Context(), id)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) updateProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		s.notFound(w, "product")
		return
	}
	var req inventory.ProductRequest
	if !decode(w, r, &req) {
		return
	}
	p, err := s.svc.UpdateProduct(r.Context(), id, req)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) deleteProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		s.notFound(w, "product")
		return
	}
	if err := s.svc.DeleteProduct(r.Context(), id); err != nil {
		s.writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) adjustStock(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		s.notFound(w, "product")
		return
	}
	var req inventory.StockRequest
	if !decode(w, r, &req) {
		return
	}
	p, m, err := s.svc.AdjustStock(r.Context(), id, req)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"product": p, "movement": m})
}

func (s *Server) listMovements(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		s.notFound(w, "product")
		return
	}
	ms, err := s.svc.ListMovements(r.Context(), id)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": ms})
}

func (s *Server) listOrders(w http.ResponseWriter, r *http.Request) {
	page, err := s.svc.ListOrders(r.Context(), queryInt(r, "page", 1), queryInt(r, "limit", 20))
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) createOrder(w http.ResponseWriter, r *http.Request) {
	var req inventory.OrderRequest
	if !decode(w, r, &req) {
		return
	}
	o, replayed, err := s.svc.CreateOrder(r.Context(), req, r.Header.Get("Idempotency-Key"))
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	if replayed {
		w.Header().Set("Idempotent-Replayed", "true")
	}
	writeJSON(w, http.StatusCreated, o)
}

func (s *Server) getOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		s.notFound(w, "order")
		return
	}
	o, err := s.svc.GetOrder(r.Context(), id)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func (s *Server) cancelOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		s.notFound(w, "order")
		return
	}
	o, err := s.svc.CancelOrder(r.Context(), id)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func (s *Server) summary(w http.ResponseWriter, r *http.Request) {
	sum, err := s.svc.Summary(r.Context())
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

func (s *Server) dailySales(w http.ResponseWriter, r *http.Request) {
	rep, err := s.svc.DailySales(r.Context(), r.URL.Query().Get("date"))
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}
