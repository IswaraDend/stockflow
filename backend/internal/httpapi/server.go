// Package httpapi exposes the inventory service over the JSON contract.
package httpapi

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"stockflow/backend/internal/inventory"
)

type Server struct {
	svc         *inventory.Service
	log         *slog.Logger
	corsOrigins map[string]bool
}

type Options struct {
	Logger *slog.Logger
	// CORSOrigins enables CORS for these origins. Empty in the default setup,
	// because the Vite dev server / nginx proxy /api to the backend (same origin).
	CORSOrigins []string
}

func New(svc *inventory.Service, opts Options) http.Handler {
	s := &Server{svc: svc, log: opts.Logger, corsOrigins: map[string]bool{}}
	if s.log == nil {
		s.log = slog.Default()
	}
	for _, o := range opts.CORSOrigins {
		if o = strings.TrimSpace(o); o != "" {
			s.corsOrigins[o] = true
		}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/products", s.listProducts)
	mux.HandleFunc("POST /api/products", s.createProduct)
	mux.HandleFunc("GET /api/products/{id}", s.getProduct)
	mux.HandleFunc("PUT /api/products/{id}", s.updateProduct)
	mux.HandleFunc("DELETE /api/products/{id}", s.deleteProduct)
	mux.HandleFunc("POST /api/products/{id}/stock", s.adjustStock)
	mux.HandleFunc("GET /api/products/{id}/movements", s.listMovements)
	mux.HandleFunc("GET /api/orders", s.listOrders)
	mux.HandleFunc("POST /api/orders", s.createOrder)
	mux.HandleFunc("GET /api/orders/{id}", s.getOrder)
	mux.HandleFunc("POST /api/orders/{id}/cancel", s.cancelOrder)
	mux.HandleFunc("GET /api/summary", s.summary)
	mux.HandleFunc("GET /api/reports/daily-sales", s.dailySales)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeErrorBody(w, http.StatusNotFound, errorBody{Code: inventory.CodeNotFound, Message: "route not found"})
	})

	return s.recoverer(s.logRequests(s.cors(mux)))
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				s.log.Error("panic", "path", r.URL.Path, "panic", rec)
				writeErrorBody(w, http.StatusInternalServerError, errorBody{Code: "INTERNAL", Message: "internal server error"})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		s.log.Info("request", "method", r.Method, "path", r.URL.Path, "status", rec.status, "dur", time.Since(start).String())
	})
}

func (s *Server) cors(next http.Handler) http.Handler {
	if len(s.corsOrigins) == 0 {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); s.corsOrigins[origin] {
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Vary", "Origin")
			h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			h.Set("Access-Control-Allow-Headers", "Content-Type, Idempotency-Key")
			h.Set("Access-Control-Expose-Headers", "Idempotent-Replayed")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
