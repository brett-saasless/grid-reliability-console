package api

import "net/http"

// cors lets the browser pages of the origins in Config.AskMeOrigins call h.
// The match is exact and case-sensitive; there is no wildcard and no
// credentials header. A request with no Origin, or one off the list, still
// reaches h, but without any Access-Control-* header, so the browser refuses
// to hand the response to the other site. Vary: Origin is always set so a
// cache never serves one origin's answer to another.
func (s *Server) cors(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Origin")
		if o := r.Header.Get("Origin"); o != "" && s.originAllowed(o) {
			w.Header().Set("Access-Control-Allow-Origin", o)
			if r.Method == http.MethodOptions {
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
				w.Header().Set("Access-Control-Max-Age", "600")
			}
		}
		h(w, r)
	}
}

func (s *Server) originAllowed(o string) bool {
	for _, a := range s.cfg.AskMeOrigins {
		if o == a {
			return true
		}
	}
	return false
}

// preflight answers a CORS preflight; cors adds the headers when the origin
// is listed.
func (s *Server) preflight(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
