package presets

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
)

const maxBody = 1 << 20 // 1 MiB is far beyond any real preset

// Register wires the preset routes the UI calls (response shapes match the C++ proxy):
//
//	GET    /api/presets                → {name: bundle, …}
//	PUT    /api/presets/{name}         → {"name", "preset", "persisted": true}
//	DELETE /api/presets/{name}         → {"name", "removed"}
//	GET    /api/presets/{name}/export  → the bundle, as a download
func Register(mux *http.ServeMux, s *Store) {
	mux.HandleFunc("GET /api/presets", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, s.List())
	})
	mux.HandleFunc("PUT /api/presets/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		if err := ValidName(name); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		var body map[string]any
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&body); err != nil {
			writeErr(w, http.StatusBadRequest, errors.New("body must be a JSON object: "+err.Error()))
			return
		}
		bundle, err := Normalize(body)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if err := s.Put(name, bundle); err != nil {
			log.Printf("presets: save %q: %v", name, err)
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		log.Printf("presets: saved %q (mode=%v)", name, bundle["mode"])
		writeJSON(w, http.StatusOK, map[string]any{"name": name, "preset": bundle, "persisted": true})
	})
	mux.HandleFunc("DELETE /api/presets/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		if err := ValidName(name); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		removed, err := s.Delete(name)
		if err != nil {
			log.Printf("presets: delete %q: %v", name, err)
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		if removed {
			log.Printf("presets: removed %q", name)
		}
		writeJSON(w, http.StatusOK, map[string]any{"name": name, "removed": removed})
	})
	mux.HandleFunc("GET /api/presets/{name}/export", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		b, ok := s.Get(name)
		if !ok {
			writeErr(w, http.StatusNotFound, errors.New("preset not found"))
			return
		}
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.json"`)
		writeJSON(w, http.StatusOK, b)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("presets: encode response: %v", err)
	}
}

func writeErr(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}
