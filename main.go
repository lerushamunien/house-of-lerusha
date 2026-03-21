package main

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"net/smtp"
	"strconv"

	_ "github.com/mattn/go-sqlite3"
)

var db *sql.DB

func main() {
	var err error
	db, err = sql.Open("sqlite3", "./orders.db")
	createTable := `
CREATE TABLE IF NOT EXISTS orders (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    customer_name TEXT,
    phone TEXT,
    soji_100 INTEGER,
    soji_100_almonds BOOLEAN,
    soji_400 INTEGER,
    soji_400_almonds BOOLEAN,
    samoosa_cheese INTEGER,
    samoosa_potato INTEGER,
    samoosa_lamb INTEGER,
    samoosa_chicken INTEGER,
    samoosa_beef INTEGER,
    masala_50 INTEGER,
    masala_100 INTEGER,
    total_price REAL,
    collection_date TEXT,
    notes TEXT
);`

	_, err = db.Exec(createTable)
	if err != nil {
		log.Fatal(err)
	}

	defer db.Close()

	http.Handle("/web/", http.StripPrefix("/web/", http.FileServer(http.Dir("web"))))

	// set up routes
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, "web/templates/index.html") })
	http.HandleFunc("/products", productsHandler)
	http.HandleFunc("/order", orderHandler)
	http.HandleFunc("/submit-order", submitOrderHandler)
	http.HandleFunc("/confirmation", confirmationHandler)

	//start server
	fmt.Println("Server running on http://localhost:8080")
	http.ListenAndServe(":8080", nil)
}

// -- handlers --
func productsHandler(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, "web/templates/products.html")
}

func orderHandler(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, "web/templates/order.html")
}

func submitOrderHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/order", http.StatusSeeOther)
		return
	}

	r.ParseForm()

	// Customer info
	name := r.FormValue("name")
	phone := r.FormValue("phone")
	collectionDate := "20 April 2026"
	notes := r.FormValue("notes")

	// Product quantities
	soji100, _ := strconv.Atoi(r.FormValue("soji_100"))
	soji100Almonds := r.FormValue("soji_100_almonds") == "on"
	soji400, _ := strconv.Atoi(r.FormValue("soji_400"))
	soji400Almonds := r.FormValue("soji_400_almonds") == "on"

	samoosaCheese, _ := strconv.Atoi(r.FormValue("samoosa_cheese"))
	samoosaPotato, _ := strconv.Atoi(r.FormValue("samoosa_potato"))
	samoosaLamb, _ := strconv.Atoi(r.FormValue("samoosa_lamb"))
	samoosaChicken, _ := strconv.Atoi(r.FormValue("samoosa_chicken"))
	samoosaBeef, _ := strconv.Atoi(r.FormValue("samoosa_beef"))

	masala50, _ := strconv.Atoi(r.FormValue("masala_50"))
	masala100, _ := strconv.Atoi(r.FormValue("masala_100"))

	// Prices
	total := 0.0
	total += float64(soji100) * 25
	if soji100Almonds {
		total += float64(soji100) * 3
	}
	total += float64(soji400) * 90
	if soji400Almonds {
		total += float64(soji400) * 5
	}
	total += float64(samoosaCheese) * 55
	total += float64(samoosaPotato) * 55
	total += float64(samoosaLamb) * 60
	total += float64(samoosaChicken) * 60
	total += float64(samoosaBeef) * 60
	total += float64(masala50) * 50
	total += float64(masala100) * 90

	// Build order summary
	orderSummary := fmt.Sprintf(`
Customer: %s
Phone: %s
Collection Date: %s
Soji 100ml: %d, Almonds: %v
Soji 400ml: %d, Almonds: %v
Samoosa Cheese: %d
Samoosa Potato: %d
Samoosa Lamb: %d
Samoosa Chicken: %d
Samoosa Beef: %d
Masala 50g: %d
Masala 100g: %d
Total Price: R%.2f
Notes: %s
`, name, phone, collectionDate, soji100, soji100Almonds, soji400, soji400Almonds,
		samoosaCheese, samoosaPotato, samoosaLamb, samoosaChicken, samoosaBeef,
		masala50, masala100, total, notes)

	fmt.Println(orderSummary) // for debugging

	// Send email
	sendEmail(orderSummary)

	// Save to DB
	_, err := db.Exec(`INSERT INTO orders (
        customer_name, phone, collection_date,
        soji_100, soji_100_almonds, soji_400, soji_400_almonds,
        samoosa_cheese, samoosa_potato, samoosa_lamb, samoosa_chicken, samoosa_beef,
        masala_50, masala_100, total_price, notes
    ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		name, phone, collectionDate, soji100, soji100Almonds, soji400, soji400Almonds,
		samoosaCheese, samoosaPotato, samoosaLamb, samoosaChicken, samoosaBeef,
		masala50, masala100, total, notes)
	if err != nil {
		fmt.Println("Error saving order:", err)
	}

	http.Redirect(w, r, fmt.Sprintf("/confirmation?name=%s&total=%.2f&date=%s", name, total, collectionDate), http.StatusSeeOther)
}

func confirmationHandler(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, "web/templates/confirmation.html")
}

// Email function
func sendEmail(orderSummary string) {
	from := "lerushisonfire3@gmail.com"
	password := "oiux hwgk pdrr bhhc"
	to := []string{"lerushisonfire3@gmail.com"}

	msg := []byte("Subject: New Order!\r\n\r\n" + orderSummary)

	auth := smtp.PlainAuth("", from, password, "smtp.gmail.com")
	err := smtp.SendMail("smtp.gmail.com:587", auth, from, to, msg)
	if err != nil {
		fmt.Println("Error sending email:", err)
	} else {
		fmt.Println("Email sent successfully!")
	}
}
