package main

import "net/http"

func productsHandler(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, "web/templates/products.html")
}