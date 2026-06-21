package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"html"
	"log"
	"net/http"
	"net/smtp"
	"os"
	"strings"

	_ "github.com/mattn/go-sqlite3"
)

var db *sql.DB

func main() {
	var err error
	db, err = sql.Open("sqlite3", "./orders.db")
	if err != nil {
		log.Fatal(err)
	}

	_, err = db.Exec(`
CREATE TABLE IF NOT EXISTS reviews (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    created_at     DATETIME DEFAULT CURRENT_TIMESTAMP,
    name           TEXT NOT NULL,
    email          TEXT,
    title          TEXT NOT NULL,
    comment        TEXT NOT NULL,
    overall_rating INTEGER NOT NULL,
    products       TEXT NOT NULL,
    approved       INTEGER DEFAULT 0
);`)
	if err != nil {
		log.Fatal(err)
	}

	// Orders table
	createOrdersTable := `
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
    collection_date_soji TEXT DEFAULT '',
    collection_date_masala TEXT DEFAULT '',
    collection_date_samoosa TEXT DEFAULT '',
    notes TEXT
);`
	_, err = db.Exec(createOrdersTable)
	if err != nil {
		log.Fatal(err)
	}

	// Migrate: add the 3 precise collection date columns if they don't exist yet.
	// SQLite doesn't support IF NOT EXISTS on ALTER TABLE, so we probe first.
	migrateCols := []struct{ col, def string }{
		{"collection_date_soji", "TEXT DEFAULT ''"},
		{"collection_date_masala", "TEXT DEFAULT ''"},
		{"collection_date_samoosa", "TEXT DEFAULT ''"},
	}
	for _, m := range migrateCols {
		var dummy string
		err := db.QueryRow(`SELECT ` + m.col + ` FROM orders LIMIT 1`).Scan(&dummy)
		if err != nil && strings.Contains(err.Error(), "no such column") {
			_, alterErr := db.Exec(`ALTER TABLE orders ADD COLUMN ` + m.col + ` ` + m.def)
			if alterErr != nil {
				log.Printf("Warning: could not add column %s: %v", m.col, alterErr)
			}
		}
	}

	// Settings table — key/value store for admin-controlled config
	_, err = db.Exec(`
CREATE TABLE IF NOT EXISTS settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL DEFAULT ''
);`)
	if err != nil {
		log.Fatal(err)
	}

	// Seed default setting keys so they always exist
	for _, key := range []string{"collection_date_soji", "collection_date_masala", "collection_date_samoosa"} {
		_, _ = db.Exec(`INSERT OR IGNORE INTO settings (key, value) VALUES (?, '')`, key)
	}

	defer db.Close()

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
	http.HandleFunc("/confirmation", confirmationHandler)
	http.HandleFunc("/leave-a-review", reviewsHandler)
	http.HandleFunc("/view-reviews", viewAllReviewsHandler)
	http.HandleFunc("/api/reviews", apiReviewsHandler)
	http.HandleFunc("/admin", adminHandler)
	http.HandleFunc("/admin/reviews", adminReviewsHandler)
	http.HandleFunc("/submit-review", submitReviewHandler)
	http.HandleFunc("/admin/save-settings", saveSettingsHandler)

	fmt.Println("Server running on http://localhost:8080")
	http.ListenAndServe(":8080", nil)
}

// -- helpers --

// getSetting reads a single value from the settings table.
func getSetting(key string) string {
	var value string
	err := db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&value)
	if err != nil {
		return ""
	}
	return value
}

// getCollectionDates returns all 3 collection dates from the settings table.
func getCollectionDates() (soji, masala, samoosa string) {
	return getSetting("collection_date_soji"),
		getSetting("collection_date_masala"),
		getSetting("collection_date_samoosa")
}

// displayDate returns the date string, or "To be announced" if blank.
func displayDate(d string) string {
	if strings.TrimSpace(d) == "" {
		return "To be announced"
	}
	return d
}

// -- handlers --

func productsHandler(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, "web/templates/products.html")
}

func orderHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		submitOrderHandler(w, r)
		return
	}

	samoosaDate := getSetting("collection_date_samoosa")
	sojiDate := getSetting("collection_date_soji")
	masalaDate := getSetting("collection_date_masala")

	samoosaOpen := samoosaDate != ""
	sojiOpen := sojiDate != ""
	masalaOpen := masalaDate != ""

	buildCard := func(id, name, desc, priceLabel string, price int, open bool, date string, hasAlmonds bool, almondExtra int) string {
		disabledClass := ""
		badge := `<span class="avail-badge open">● Open</span>`
		collectionInfo := ""
		if date != "" {
			collectionInfo = fmt.Sprintf(`<div class="card-collection">Collection: <span>%s</span></div>`, html.EscapeString(date))
		}
		controls := fmt.Sprintf(`
        <div class="card-controls">
            <div class="qty-wrap">
                <span class="qty-label">Qty</span>
                <button class="qty-btn" onclick="changeQty('%s','%s',%d,-1)">−</button>
                <span class="qty-num" id="qty-%s">0</span>
                <button class="qty-btn" onclick="changeQty('%s','%s',%d,1)">+</button>
            </div>`, id, html.EscapeString(name), price, id, id, html.EscapeString(name), price)
		if hasAlmonds {
			controls += fmt.Sprintf(`
            <label class="almond-toggle">
                <input type="checkbox" id="almond-%s" onchange="toggleAlmonds('%s',%d)"/>
                <div class="toggle-pill"></div>
                Add almonds (+R%d)
            </label>`, id, id, almondExtra, almondExtra)
		}
		controls += `</div>`

		if !open {
			disabledClass = " disabled"
			badge = `<span class="avail-badge closed">● Unavailable</span>`
			controls = `<div class="card-controls" style="margin-top:.8rem">
                <span style="font-size:.75rem;color:var(--disabled);font-style:italic">
                    Not available at this time
                </span>
            </div>`
		}

		return fmt.Sprintf(`
        <div class="product-card%s">
            <div class="card-top">
                <div class="card-info">
                    <div class="card-name">%s</div>
                    <div class="card-desc">%s</div>
                    <div class="card-price">%s</div>
                    %s
                </div>
                %s
            </div>
            %s
        </div>`,
			disabledClass,
			html.EscapeString(name),
			html.EscapeString(desc),
			priceLabel, collectionInfo, badge, controls,
		)
	}

	// Samoosa cards
	samoosaCards := ""
	for _, s := range []struct {
		id, name, desc string
		price          int
	}{
		{"samo_potato", "Potato", "Classic spiced potato filling, crispy and golden.", 60},
		{"samo_cheese", "Sweetcorn & Cheese", "Sweet corn and melted cheese in every bite.", 60},
		{"samo_beef", "Beef Mince", "Richly spiced beef mince, folded with love.", 65},
		{"samo_lamb", "Lamb Mince", "Tender lamb mince with warming spices.", 65},
		{"samo_chicken", "Chicken Mince", "Light and flavourful chicken mince filling.", 65},
	} {
		samoosaCards += buildCard(s.id, s.name, s.desc, fmt.Sprintf("R%d per dozen", s.price), s.price, samoosaOpen, samoosaDate, false, 0)
	}

	// Soji cards
	sojiCards := buildCard("soji_100", "Soji 100ml", "One serving of silky, fragrant semolina pudding.", "R25 — almonds +R3", 25, sojiOpen, sojiDate, true, 3)
	sojiCards += buildCard("soji_400", "Soji 400ml", "Four servings — perfect for the whole family.", "R90 — almonds +R5", 90, sojiOpen, sojiDate, true, 5)

	// Masala cards
	masalaCards := buildCard("masala_50", "All-in-One Masala 50g", "Our signature blend, ground and packed in-house.", "R50", 50, masalaOpen, masalaDate, false, 0)
	masalaCards += buildCard("masala_100", "All-in-One Masala 100g", "The larger pack — stock your kitchen for longer.", "R90", 90, masalaOpen, masalaDate, false, 0)

	tmplBytes, err := os.ReadFile("web/templates/order.html")
	if err != nil {
		http.Error(w, "order template missing: "+err.Error(), 500)
		return
	}
	page := string(tmplBytes)
	page = strings.ReplaceAll(page, "{{SAMOOSA_CARDS}}", samoosaCards)
	page = strings.ReplaceAll(page, "{{SOJI_CARDS}}", sojiCards)
	page = strings.ReplaceAll(page, "{{MASALA_CARDS}}", masalaCards)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(page))
}

func submitOrderHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/order", http.StatusSeeOther)
		return
	}

	// Frontend posts JSON, not a form
	var body struct {
		Name  string  `json:"name"`
		Phone string  `json:"phone"`
		Email string  `json:"email"`
		Notes string  `json:"notes"`
		Total float64 `json:"total"`
		Items []struct {
			ID        string  `json:"id"`
			Name      string  `json:"name"`
			Qty       int     `json:"qty"`
			UnitPrice float64 `json:"unitPrice"`
			Almonds   bool    `json:"almonds"`
		} `json:"items"`
	}

	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid request: "+err.Error(), 400)
		return
	}

	// Collection dates from settings
	dateSoji, dateMasala, dateSamoosa := getCollectionDates()

	// Map items back to individual product quantities
	var soji100, soji400 int
	var soji100Almonds, soji400Almonds bool
	var samoosaCheese, samoosaPotato, samoosaLamb, samoosaChicken, samoosaBeef int
	var masala50, masala100 int

	for _, item := range body.Items {
		switch item.ID {
		case "soji_100":
			soji100 = item.Qty
			soji100Almonds = item.Almonds
		case "soji_400":
			soji400 = item.Qty
			soji400Almonds = item.Almonds
		case "samo_cheese":
			samoosaCheese = item.Qty
		case "samo_potato":
			samoosaPotato = item.Qty
		case "samo_lamb":
			samoosaLamb = item.Qty
		case "samo_chicken":
			samoosaChicken = item.Qty
		case "samo_beef":
			samoosaBeef = item.Qty
		case "masala_50":
			masala50 = item.Qty
		case "masala_100":
			masala100 = item.Qty
		}
	}

	// Build email summary
	orderSummary := fmt.Sprintf(`
New Order from House of Lerusha

Customer: %s
Phone:    %s
Email:    %s

--- 🍮 Soji (Collection: %s) ---
Soji 100ml: %d%s
Soji 400ml: %d%s

--- 🥟 Samoosas (Collection: %s) ---
Sweetcorn & Cheese: %d
Potato:             %d
Lamb:               %d
Chicken:            %d
Beef:               %d

--- 🌶️ Masala (Collection: %s) ---
Masala 50g:  %d
Masala 100g: %d

Total: R%.2f
Notes: %s
`,
		body.Name, body.Phone, body.Email,
		displayDate(dateSoji),
		soji100, map[bool]string{true: " (+ almonds)", false: ""}[soji100Almonds],
		soji400, map[bool]string{true: " (+ almonds)", false: ""}[soji400Almonds],
		displayDate(dateSamoosa),
		samoosaCheese, samoosaPotato, samoosaLamb, samoosaChicken, samoosaBeef,
		displayDate(dateMasala),
		masala50, masala100,
		body.Total, body.Notes,
	)

	fmt.Println(orderSummary)
	// Email to you
	sendEmail("lerushisonfire3@gmail.com", "New Order!", orderSummary)

	// Confirmation email to the customer
	customerMsg := fmt.Sprintf(`Hi %s,

Thank you for your order with House of Lerusha! 🌹

Here's a summary of what you ordered:

%s

We'll be in touch with collection details. Payment is on collection.

With love,
House of Lerusha`, body.Name, orderSummary)

	sendEmail(body.Email, "Your Order Confirmation – House of Lerusha", customerMsg)

	_, err := db.Exec(`INSERT INTO orders (
		customer_name, phone,
		collection_date,
		collection_date_soji, collection_date_masala, collection_date_samoosa,
		soji_100, soji_100_almonds, soji_400, soji_400_almonds,
		samoosa_cheese, samoosa_potato, samoosa_lamb, samoosa_chicken, samoosa_beef,
		masala_50, masala_100, total_price, notes
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		body.Name, body.Phone,
		displayDate(dateSamoosa),
		displayDate(dateSoji), displayDate(dateMasala), displayDate(dateSamoosa),
		soji100, soji100Almonds, soji400, soji400Almonds,
		samoosaCheese, samoosaPotato, samoosaLamb, samoosaChicken, samoosaBeef,
		masala50, masala100, body.Total, body.Notes,
	)
	if err != nil {
		fmt.Println("Error saving order:", err)
	}

	w.WriteHeader(http.StatusOK)
}

func confirmationHandler(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, "web/templates/confirmation.html")
}

func reviewsHandler(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, "web/templates/leave-a-review.html")
}

func viewAllReviewsHandler(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, "web/templates/reviews.html")
}

// saveSettingsHandler handles the admin settings form POST.
func saveSettingsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/admin", http.StatusSeeOther)
		return
	}

	r.ParseForm()

	updates := []struct{ k, v string }{
		{"collection_date_soji", strings.TrimSpace(r.FormValue("collection_date_soji"))},
		{"collection_date_masala", strings.TrimSpace(r.FormValue("collection_date_masala"))},
		{"collection_date_samoosa", strings.TrimSpace(r.FormValue("collection_date_samoosa"))},
	}

	for _, kv := range updates {
		_, err := db.Exec(
			`INSERT INTO settings (key, value) VALUES (?, ?)
			 ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
			kv.k, kv.v,
		)
		if err != nil {
			http.Error(w, "Failed to save settings: "+err.Error(), 500)
			return
		}
	}

	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}

func adminHandler(w http.ResponseWriter, r *http.Request) {

	// Read current settings to pre-fill the form
	dateSoji, dateMasala, dateSamoosa := getCollectionDates()

	rows, err := db.Query(`
        SELECT customer_name, phone, total_price,
        soji_100, soji_100_almonds,
        soji_400, soji_400_almonds,
        samoosa_cheese, samoosa_potato, samoosa_lamb,
        samoosa_chicken, samoosa_beef,
        masala_50, masala_100
        FROM orders ORDER BY id DESC`)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()

	// Totals
	var totalSoji100, totalSoji400 int
	var totalSoji100Almonds, totalSoji400Almonds int
	var totalCheese, totalPotato, totalLamb, totalChicken, totalBeef int
	var totalMasala50, totalMasala100 int

	var tableRows string

	for rows.Next() {
		var name, phone string
		var total float64
		var soji100, soji400 int
		var soji100Almonds, soji400Almonds bool
		var cheese, potato, lamb, chicken, beef int
		var masala50, masala100 int

		err := rows.Scan(
			&name, &phone, &total,
			&soji100, &soji100Almonds,
			&soji400, &soji400Almonds,
			&cheese, &potato, &lamb,
			&chicken, &beef,
			&masala50, &masala100,
		)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}

		totalSoji100 += soji100
		totalSoji400 += soji400
		if soji100Almonds {
			totalSoji100Almonds += soji100
		}
		if soji400Almonds {
			totalSoji400Almonds += soji400
		}
		totalCheese += cheese
		totalPotato += potato
		totalLamb += lamb
		totalChicken += chicken
		totalBeef += beef
		totalMasala50 += masala50
		totalMasala100 += masala100

		almondPill := func(has bool) string {
			if has {
				return `<span class="almond-pill">🌰 almonds</span>`
			}
			return ""
		}

		detailLine := func(label string, qty int) string {
			if qty == 0 {
				return ""
			}
			return fmt.Sprintf(`<div class="order-detail-line"><span>%s</span><span>%d</span></div>`, label, qty)
		}

		soji100Line := ""
		if soji100 > 0 {
			soji100Line = fmt.Sprintf(
				`<div class="order-detail-line"><span>Soji 100ml %s</span><span>%d</span></div>`,
				almondPill(soji100Almonds), soji100,
			)
		}
		soji400Line := ""
		if soji400 > 0 {
			soji400Line = fmt.Sprintf(
				`<div class="order-detail-line"><span>Soji 400ml %s</span><span>%d</span></div>`,
				almondPill(soji400Almonds), soji400,
			)
		}

		tableRows += fmt.Sprintf(`
		<tr>
			<td>
				<div class="td-name">%s</div>
			</td>
			<td>
				<div class="td-phone">%s</div>
			</td>
			<td>
				%s
				%s
				%s
				%s
				%s
				%s
				%s
				%s
				%s
			</td>
			<td>
				<div class="td-total">R%.2f</div>
			</td>
		</tr>`,
			html.EscapeString(name),
			html.EscapeString(phone),
			soji100Line,
			soji400Line,
			detailLine("🧀 Cheese (doz)", cheese),
			detailLine("🥔 Potato (doz)", potato),
			detailLine("🐑 Lamb (doz)", lamb),
			detailLine("🍗 Chicken (doz)", chicken),
			detailLine("🥩 Beef (doz)", beef),
			detailLine("Masala 50g", masala50),
			detailLine("Masala 100g", masala100),
			total,
		)
	}

	tmplBytes, err := os.ReadFile("web/templates/admindashboard.html")
	if err != nil {
		http.Error(w, "dashboard template missing: "+err.Error(), 500)
		return
	}
	page := string(tmplBytes)

	hiddenData := fmt.Sprintf(`
	<span id="data-soji100"   style="display:none">%d</span>
	<span id="data-soji400"   style="display:none">%d</span>
	<span id="data-soji100a"  style="display:none">%d</span>
	<span id="data-soji400a"  style="display:none">%d</span>
	<span id="data-cheese"    style="display:none">%d</span>
	<span id="data-potato"    style="display:none">%d</span>
	<span id="data-lamb"      style="display:none">%d</span>
	<span id="data-chicken"   style="display:none">%d</span>
	<span id="data-beef"      style="display:none">%d</span>
	<span id="data-masala50"  style="display:none">%d</span>
	<span id="data-masala100" style="display:none">%d</span>`,
		totalSoji100, totalSoji400,
		totalSoji100Almonds, totalSoji400Almonds,
		totalCheese, totalPotato, totalLamb, totalChicken, totalBeef,
		totalMasala50, totalMasala100,
	)

	// Settings form — injected via {{SETTINGS_FORM}} in the template
	settingsForm := fmt.Sprintf(`
<section class="settings-section">
  <h2>⚙️ Collection Date Settings</h2>
  <p class="settings-note">
    Set the collection date for each product group. Leave a field blank to disable
    ordering for that group — customers will see "Next order date to be announced"
    and the order card will be disabled.
  </p>
  <form method="POST" action="/admin/save-settings" class="settings-form">
    <div class="settings-row">
      <label for="date_soji">🍮 Soji (100ml &amp; 400ml)</label>
      <input
        type="text"
        id="date_soji"
        name="collection_date_soji"
        value="%s"
        placeholder="e.g. 4 May 2026"
      />
    </div>
    <div class="settings-row">
      <label for="date_samoosa">🥟 Samoosas (all variants)</label>
      <input
        type="text"
        id="date_samoosa"
        name="collection_date_samoosa"
        value="%s"
        placeholder="e.g. 20 April 2026"
      />
    </div>
    <div class="settings-row">
      <label for="date_masala">🌶️ Masala (50g &amp; 100g)</label>
      <input
        type="text"
        id="date_masala"
        name="collection_date_masala"
        value="%s"
        placeholder="e.g. 20 April 2026"
      />
    </div>
    <button type="submit" class="settings-save-btn">💾 Save Dates</button>
  </form>
</section>
`,
		html.EscapeString(dateSoji),
		html.EscapeString(dateSamoosa),
		html.EscapeString(dateMasala),
	)

	replacements := map[string]string{
		"{{ORDERS_ROWS}}":           tableRows + hiddenData,
		"{{SETTINGS_FORM}}":         settingsForm,
		"{{TOTAL_SOJI100}}":         fmt.Sprintf("%d", totalSoji100),
		"{{TOTAL_SOJI100_ALMONDS}}": fmt.Sprintf("%d", totalSoji100Almonds),
		"{{TOTAL_SOJI400}}":         fmt.Sprintf("%d", totalSoji400),
		"{{TOTAL_SOJI400_ALMONDS}}": fmt.Sprintf("%d", totalSoji400Almonds),
		"{{TOTAL_CHEESE}}":          fmt.Sprintf("%d", totalCheese),
		"{{TOTAL_POTATO}}":          fmt.Sprintf("%d", totalPotato),
		"{{TOTAL_LAMB}}":            fmt.Sprintf("%d", totalLamb),
		"{{TOTAL_CHICKEN}}":         fmt.Sprintf("%d", totalChicken),
		"{{TOTAL_BEEF}}":            fmt.Sprintf("%d", totalBeef),
		"{{TOTAL_MASALA50}}":        fmt.Sprintf("%d", totalMasala50),
		"{{TOTAL_MASALA100}}":       fmt.Sprintf("%d", totalMasala100),
	}

	for placeholder, value := range replacements {
		page = strings.ReplaceAll(page, placeholder, value)
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(page))
}

// Email function
func sendEmail(to string, subject string, body string) {
	from := "lerushisonfire3@gmail.com"
	password := "oiux hwgk pdrr bhhc"

	msg := []byte("Subject: " + subject + "\r\n\r\n" + body)

	auth := smtp.PlainAuth("", from, password, "smtp.gmail.com")
	err := smtp.SendMail("smtp.gmail.com:587", auth, from, []string{to}, msg)
	if err != nil {
		fmt.Println("Error sending email to", to, ":", err)
	} else {
		fmt.Println("Email sent to", to)
	}
}

func submitReviewHandler(w http.ResponseWriter, r *http.Request) {
	fmt.Println("DEBUG: submit called, method:", r.Method, "url", r.URL.Path)
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/leave-a-review", http.StatusSeeOther)

		return
	}

	var req struct {
		Name          string `json:"name"`
		Email         string `json:"email"`
		Title         string `json:"title"`
		Comment       string `json:"comment"`
		OverallRating int    `json:"overallRating"`
		Products      []struct {
			Name   string `json:"name"`
			Rating int    `json:"rating"`
		} `json:"products"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", 400)
		return
	}

	if req.Name == "" || req.Title == "" || req.Comment == "" ||
		req.OverallRating < 1 || len(req.Products) == 0 {
		http.Error(w, "missing required fields", 400)
		return
	}

	productsJSON, _ := json.Marshal(req.Products)

	_, err := db.Exec(`
        INSERT INTO reviews (name, email, title, comment, overall_rating, products)
        VALUES (?, ?, ?, ?, ?, ?)`,
		req.Name, req.Email, req.Title, req.Comment,
		req.OverallRating, string(productsJSON),
	)
	if err != nil {
		http.Error(w, "could not save review: "+err.Error(), 500)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func adminReviewsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		r.ParseForm()
		action := r.FormValue("action")
		id := r.FormValue("id")
		switch action {
		case "approve":
			db.Exec(`UPDATE reviews SET approved = 1 WHERE id = ?`, id)
		case "reject":
			db.Exec(`DELETE FROM reviews WHERE id = ?`, id)
		}
		http.Redirect(w, r, "/admin/reviews", http.StatusSeeOther)
		return
	}

	rows, err := db.Query(`
        SELECT id, created_at, name, email, title, comment, overall_rating, products, approved
        FROM reviews ORDER BY approved ASC, created_at DESC`)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()

	type ProductRating struct {
		Name   string `json:"name"`
		Rating int    `json:"rating"`
	}

	var pendingHTML, approvedHTML string
	pendingCount := 0

	for rows.Next() {
		var id, overallRating, approved int
		var createdAt, name, email, title, comment, productsJSON string
		rows.Scan(&id, &createdAt, &name, &email, &title, &comment, &overallRating, &productsJSON, &approved)

		var products []ProductRating
		json.Unmarshal([]byte(productsJSON), &products)

		stars := strings.Repeat("★", overallRating) + strings.Repeat("☆", 5-overallRating)

		var prodLines string
		for _, p := range products {
			ps := strings.Repeat("★", p.Rating) + strings.Repeat("☆", 5-p.Rating)
			prodLines += fmt.Sprintf(`<div style="font-size:.78rem;color:#8a5a62;padding:.1rem 0">%s <span style="color:#c9973a">%s</span></div>`,
				html.EscapeString(p.Name), ps)
		}

		emailStr := ""
		if email != "" {
			emailStr = fmt.Sprintf(`· %s`, html.EscapeString(email))
		}

		actionBtns := ""
		statusBadge := `<span style="background:rgba(74,122,66,.12);color:#4a7a42;font-size:.62rem;padding:.2rem .6rem;border-radius:2rem">✓ APPROVED</span>`
		if approved == 0 {
			pendingCount++
			statusBadge = `<span style="background:rgba(181,113,58,.12);color:#b5713a;font-size:.62rem;padding:.2rem .6rem;border-radius:2rem">⏳ PENDING</span>`
			actionBtns = fmt.Sprintf(`
                <div style="display:flex;gap:.5rem;margin-top:.8rem">
                    <form method="POST" action="/admin/reviews">
                        <input type="hidden" name="action" value="approve"/>
                        <input type="hidden" name="id" value="%d"/>
                        <button type="submit" style="background:#4a7a42;color:#fff;border:none;padding:.4rem 1rem;border-radius:8px;font-size:.75rem;cursor:pointer">✓ Approve</button>
                    </form>
                    <form method="POST" action="/admin/reviews">
                        <input type="hidden" name="action" value="reject"/>
                        <input type="hidden" name="id" value="%d"/>
                        <button type="submit" style="background:#b84a1e;color:#fff;border:none;padding:.4rem 1rem;border-radius:8px;font-size:.75rem;cursor:pointer" onclick="return confirm('Delete this review?')">✕ Reject</button>
                    </form>
                </div>`, id, id)
		}

		card := fmt.Sprintf(`
        <div style="background:#fff9f0;border:1.5px solid #e8cdd2;border-radius:14px;padding:1.2rem 1.4rem;margin-bottom:1rem">
            <div style="display:flex;justify-content:space-between;align-items:flex-start;flex-wrap:wrap;gap:.5rem;margin-bottom:.5rem">
                <div>
                    <div style="font-family:'Playfair Display',serif;font-size:1rem;font-weight:700;color:#2a1518">%s <span style="font-size:.72rem;color:#8a5a62;font-weight:400">%s</span></div>
                    <div style="font-size:.68rem;color:#8a5a62;margin-top:.1rem">%s</div>
                </div>
                <div style="display:flex;align-items:center;gap:.5rem">
                    <span style="color:#e8a020">%s</span> %s
                </div>
            </div>
            <div style="font-weight:500;font-size:.9rem;color:#2a1518;margin-bottom:.3rem">"%s"</div>
            <div style="font-size:.85rem;color:#5a3a42;line-height:1.6;margin-bottom:.5rem">%s</div>
            %s%s
        </div>`,
			html.EscapeString(name), emailStr, createdAt[:10],
			stars, statusBadge,
			html.EscapeString(title),
			html.EscapeString(comment),
			prodLines, actionBtns,
		)

		if approved == 0 {
			pendingHTML += card
		} else {
			approvedHTML += card
		}
	}

	if pendingHTML == "" {
		pendingHTML = `<p style="font-style:italic;color:#8a5a62;padding:1rem 0">No pending reviews ✦</p>`
	}
	if approvedHTML == "" {
		approvedHTML = `<p style="font-style:italic;color:#8a5a62;padding:1rem 0">No approved reviews yet.</p>`
	}

	pendingLabel := "Pending Approval"
	if pendingCount > 0 {
		pendingLabel = fmt.Sprintf(`Pending Approval <span style="background:#b5713a;color:#fff;font-size:.65rem;padding:.15rem .5rem;border-radius:2rem">%d</span>`, pendingCount)
	}

	fmt.Fprintf(w, `<!DOCTYPE html><html><head><meta charset="UTF-8"/>
<title>Reviews · Admin</title>
<link href="https://fonts.googleapis.com/css2?family=Playfair+Display:wght@700&family=DM+Sans:wght@400;500&display=swap" rel="stylesheet"/>
<style>
*{box-sizing:border-box;margin:0;padding:0}
body{font-family:'DM Sans',sans-serif;background:#fdf6ec;color:#1a1208;min-height:100vh}
nav{display:flex;align-items:center;justify-content:space-between;padding:0 2.5rem;height:64px;background:#1a1208;border-bottom:3px solid #c9973a;position:sticky;top:0;z-index:100}
.logo{font-family:'Playfair Display',serif;font-size:1.3rem;color:#c9973a}
.nav-links a{font-size:.7rem;color:#8a6a40;text-decoration:none;padding:.3rem .6rem;border-radius:6px;margin-left:.4rem;letter-spacing:.06em;text-transform:uppercase}
.nav-links a:hover{color:#e8c06a;background:rgba(201,151,58,.1)}
.container{max-width:900px;margin:0 auto;padding:2.5rem 2rem 4rem}
h1{font-family:'Playfair Display',serif;font-size:2rem;margin-bottom:.3rem}
h2{font-family:'Playfair Display',serif;font-size:1.25rem;margin:2rem 0 1rem;display:flex;align-items:center;gap:.5rem}
h2::after{content:'';flex:1;height:2px;background:linear-gradient(90deg,#e5d5b8,transparent)}
</style>
</head><body>
<nav>
  <div class="logo">House of Lerusha</div>
  <div class="nav-links">
    <a href="/admin">Dashboard</a>
    <a href="/admin/reviews">Reviews</a>
  </div>
</nav>
<div class="container">
  <h1>Reviews ⭐</h1>
  <p style="font-size:.85rem;color:#7a6050;margin-bottom:.5rem">Approve or reject before they go live on the site.</p>
  <h2>%s</h2>
  %s
  <h2>Approved</h2>
  %s
</div>
</body></html>`, pendingLabel, pendingHTML, approvedHTML)
}

func apiReviewsHandler(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query(`
        SELECT name, created_at, title, comment, overall_rating, products
        FROM reviews
        WHERE approved = 1
        ORDER BY created_at DESC
    `)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()

	type ProductRating struct {
		Name   string `json:"name"`
		Rating int    `json:"rating"`
	}
	type Review struct {
		Name          string          `json:"name"`
		Date          string          `json:"date"`
		Title         string          `json:"title"`
		Comment       string          `json:"comment"`
		OverallRating int             `json:"overallRating"`
		Products      []ProductRating `json:"products"`
	}

	var reviews []Review
	for rows.Next() {
		var name, createdAt, title, comment, productsJSON string
		var overallRating int
		rows.Scan(&name, &createdAt, &title, &comment, &overallRating, &productsJSON)

		var products []ProductRating
		json.Unmarshal([]byte(productsJSON), &products)

		// Format date as "2 Jan 2006"
		date := createdAt
		if len(createdAt) >= 10 {
			date = createdAt[:10]
		}

		reviews = append(reviews, Review{
			Name:          name,
			Date:          date,
			Title:         title,
			Comment:       comment,
			OverallRating: overallRating,
			Products:      products,
		})
	}

	if reviews == nil {
		reviews = []Review{} // return [] not null
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(reviews)
}
