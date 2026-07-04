package main

import (
	"database/sql"
	"log"
	"net/http"

	_ "github.com/mattn/go-sqlite3"
)

var db *sql.DB

func main() {
	var err error
	db, err = sql.Open("sqlite3", "./orders.db")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	setupDatabase()

	http.Handle("/web/", http.StripPrefix("/web/", http.FileServer(http.Dir("web"))))

	// Routes
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, "web/templates/index.html")
	})

	http.HandleFunc("/products", productsHandler)
	http.HandleFunc("/order", orderHandler)
	http.HandleFunc("/submit-order", submitOrderHandler)
	http.HandleFunc("/leave-a-review", reviewsHandler)
	http.HandleFunc("/view-reviews", viewAllReviewsHandler)
	http.HandleFunc("/api/reviews", apiReviewsHandler)
	http.HandleFunc("/admin", adminHandler)
	http.HandleFunc("/admin/reviews", adminReviewsHandler)
	http.HandleFunc("/submit-review", submitReviewHandler)
	http.HandleFunc("/admin/save-settings", saveSettingsHandler)
	http.HandleFunc("/admin/toggle-paid", toggleOrderPaidHandler)

	log.Println("Server running on http://localhost:8080")
	http.ListenAndServe(":8080", nil)
}