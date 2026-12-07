package handlers

import (
	"bytes"
	"html/template"
	"log"
	"net/http"
)

type MiscHandler struct{ templates *template.Template }

func NewMiscHandler() *MiscHandler {
	tmpl := template.New("")
	tmpl = template.Must(tmpl.ParseGlob("web/templates/about.html"))
	tmpl = template.Must(tmpl.ParseGlob("web/templates/terms.html"))
	tmpl = template.Must(tmpl.ParseGlob("web/templates/help.html"))
	tmpl = template.Must(tmpl.ParseGlob("web/templates/components/*.html"))
	return &MiscHandler{templates: tmpl}
}

func (h *MiscHandler) AboutPage(w http.ResponseWriter, r *http.Request) {
	var body bytes.Buffer
	if err := h.templates.ExecuteTemplate(&body, "about", ""); err != nil {
		log.Println("Template execute error:", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if _, err := body.WriteTo(w); err != nil {
		log.Println("Write page response:", err)
	}
}

func (h *MiscHandler) TermsPage(w http.ResponseWriter, r *http.Request) {
	var body bytes.Buffer
	if err := h.templates.ExecuteTemplate(&body, "terms", ""); err != nil {
		log.Println("Template execute error:", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if _, err := body.WriteTo(w); err != nil {
		log.Println("Write page response:", err)
	}
}

func (h *MiscHandler) HelpPage(w http.ResponseWriter, r *http.Request) {
	var body bytes.Buffer
	if err := h.templates.ExecuteTemplate(&body, "help", ""); err != nil {
		log.Println("Template execute error:", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if _, err := body.WriteTo(w); err != nil {
		log.Println("Write page response:", err)
	}
}
