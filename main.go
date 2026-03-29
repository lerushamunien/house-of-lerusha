package main

import (
	"html"
	"strings"
	"database/sql"
	"fmt"
	"log"
	"os"
	"net/http"
	"net/smtp"
	"strconv"

	_ "github.com/mattn/go-sqlite3"
)

var db *sql.DB

func main() {
	var err error
	db, err = sql.Open("sqlite3", "./orders.db")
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
		{"collection_date_soji",    "TEXT DEFAULT ''"},
		{"collection_date_masala",  "TEXT DEFAULT ''"},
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
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, "web/templates/index.html") })
	http.HandleFunc("/products", productsHandler)
	http.HandleFunc("/order", orderHandler)
	http.HandleFunc("/submit-order", submitOrderHandler)
	http.HandleFunc("/confirmation", confirmationHandler)
	http.HandleFunc("/admin", adminHandler)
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
	notes := r.FormValue("notes")

	// Collection dates from settings
	dateSoji, dateMasala, dateSamoosa := getCollectionDates()

	// Product quantities
	soji100, _      := strconv.Atoi(r.FormValue("soji_100"))
	soji100Almonds  := r.FormValue("soji_100_almonds") == "on"
	soji400, _      := strconv.Atoi(r.FormValue("soji_400"))
	soji400Almonds  := r.FormValue("soji_400_almonds") == "on"

	samoosaCheese,  _ := strconv.Atoi(r.FormValue("samoosa_cheese"))
	samoosaPotato,  _ := strconv.Atoi(r.FormValue("samoosa_potato"))
	samoosaLamb,    _ := strconv.Atoi(r.FormValue("samoosa_lamb"))
	samoosaChicken, _ := strconv.Atoi(r.FormValue("samoosa_chicken"))
	samoosaBeef,    _ := strconv.Atoi(r.FormValue("samoosa_beef"))

	masala50,  _ := strconv.Atoi(r.FormValue("masala_50"))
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

	// Build order summary — each group shows its own collection date
	orderSummary := fmt.Sprintf(`
Customer: %s
Phone: %s

--- 🍮 Soji (Collection: %s) ---
Soji 100ml: %d, Almonds: %v
Soji 400ml: %d, Almonds: %v

--- 🥟 Samoosas (Collection: %s) ---
Samoosa Cheese:   %d
Samoosa Potato:   %d
Samoosa Lamb:     %d
Samoosa Chicken:  %d
Samoosa Beef:     %d

--- 🌶️ Masala (Collection: %s) ---
Masala 50g:  %d
Masala 100g: %d

Total Price: R%.2f
Notes: %s
`,
		name, phone,
		displayDate(dateSoji), soji100, soji100Almonds, soji400, soji400Almonds,
		displayDate(dateSamoosa), samoosaCheese, samoosaPotato, samoosaLamb, samoosaChicken, samoosaBeef,
		displayDate(dateMasala), masala50, masala100,
		total, notes)

	fmt.Println(orderSummary) // for debugging

	sendEmail(orderSummary)

	// Save to DB — legacy collection_date keeps samoosa date for backwards compat
	_, err := db.Exec(`INSERT INTO orders (
        customer_name, phone,
        collection_date,
        collection_date_soji, collection_date_masala, collection_date_samoosa,
        soji_100, soji_100_almonds, soji_400, soji_400_almonds,
        samoosa_cheese, samoosa_potato, samoosa_lamb, samoosa_chicken, samoosa_beef,
        masala_50, masala_100, total_price, notes
    ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		name, phone,
		displayDate(dateSamoosa),
		displayDate(dateSoji), displayDate(dateMasala), displayDate(dateSamoosa),
		soji100, soji100Almonds, soji400, soji400Almonds,
		samoosaCheese, samoosaPotato, samoosaLamb, samoosaChicken, samoosaBeef,
		masala50, masala100, total, notes)
	if err != nil {
		fmt.Println("Error saving order:", err)
	}

	http.Redirect(w, r, fmt.Sprintf("/confirmation?name=%s&total=%.2f", name, total), http.StatusSeeOther)
}

func confirmationHandler(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, "web/templates/confirmation.html")
}

// saveSettingsHandler handles the admin settings form POST.
func saveSettingsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/admin", http.StatusSeeOther)
		return
	}

	r.ParseForm()

	updates := []struct{ k, v string }{
		{"collection_date_soji",    strings.TrimSpace(r.FormValue("collection_date_soji"))},
		{"collection_date_masala",  strings.TrimSpace(r.FormValue("collection_date_masala"))},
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