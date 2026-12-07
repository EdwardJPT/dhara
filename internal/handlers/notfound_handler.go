package handlers

import (
	"bytes"
	"html/template"
	"log"
	"net/http"
)

type notFoundPageData struct {
	Message string
}

func NotFoundHandler(w http.ResponseWriter, r *http.Request) {
	renderNotFound(w, "")
}

func renderNotFound(w http.ResponseWriter, message string) {
	if message == "" {
		message = "We couldn’t find the page you’re looking for. It may have moved, been deleted, or the address might be mistyped."
	}

	// the html files
	files := []string{
		"./web/templates/404.html",
		"./web/templates/components/footer.html",
	}
	tmpl, err := template.ParseFiles(files...)
	if err != nil {
		log.Println(err.Error())
		http.Error(w, "There's a problem in the server.", http.StatusInternalServerError)
		return
	}

	var body bytes.Buffer
	err = tmpl.ExecuteTemplate(&body, "404", notFoundPageData{Message: message})
	if err != nil {
		log.Println(err.Error())
		http.Error(w, "There's a problem in the server.", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	if _, err := body.WriteTo(w); err != nil {
		log.Println("Write 404 response:", err)
	}
}
