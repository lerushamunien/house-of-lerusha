package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"os"
	"strings"
	"time"
)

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

// toggleOrderPaidHandler flips the paid status on a single order, called via
// fetch() from the admin dashboard checkbox. Expects JSON: {"id": 12, "paid": true}
// and responds with JSON: {"id": 12, "paid": true, "paidAt": "2026-06-21 10:32:00"}
func toggleOrderPaidHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}

	var body struct {
		ID   int  `json:"id"`
		Paid bool `json:"paid"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid request: "+err.Error(), 400)
		return
	}
	if body.ID <= 0 {
		http.Error(w, "missing or invalid order id", 400)
		return
	}

	var result struct {
		ID     int    `json:"id"`
		Paid   bool   `json:"paid"`
		PaidAt string `json:"paidAt"`
	}
	result.ID = body.ID
	result.Paid = body.Paid

	if body.Paid {
		// Set paid = 1 and stamp paid_at with the current time.
		_, err := db.Exec(`UPDATE orders SET paid = 1, paid_at = CURRENT_TIMESTAMP WHERE id = ?`, body.ID)
		if err != nil {
			http.Error(w, "could not update order: "+err.Error(), 500)
			return
		}
		_ = db.QueryRow(`SELECT paid_at FROM orders WHERE id = ?`, body.ID).Scan(&result.PaidAt)
	} else {
		// Mark unpaid again and clear paid_at.
		_, err := db.Exec(`UPDATE orders SET paid = 0, paid_at = NULL WHERE id = ?`, body.ID)
		if err != nil {
			http.Error(w, "could not update order: "+err.Error(), 500)
			return
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

// adminHandler renders the admin dashboard: the orders table, the Sales
// Tracker / Production Totals figures (optionally scoped to ?month=2026-06),
// and the collection-date settings form.
func adminHandler(w http.ResponseWriter, r *http.Request) {

	// Optional ?month=2026-06 query param, used by both the Sales Tracker and
	// Production Totals tabs to scope their figures to one month. Defaults to
	// "all" (no filter) when not present, so the page behaves the same as
	// before for anyone hitting /admin with no query string.
	selectedMonth := strings.TrimSpace(r.URL.Query().Get("month"))

	// Read current settings to pre-fill the form
	dateSoji, dateMasala, dateSamoosa := getCollectionDates()

	rows, err := db.Query(`
        SELECT id, customer_name, phone, total_price,
        soji_100, soji_100_almonds,
        soji_400, soji_400_almonds,
        samoosa_cheese, samoosa_potato, samoosa_lamb,
        samoosa_chicken, samoosa_beef,
        masala_50, masala_100,
        collection_date, paid, paid_at, created_at
        FROM orders ORDER BY id DESC`)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()

	// Totals — these power the Production Totals tab. They're scoped to
	// selectedMonth when one is chosen, or "all time" when it's empty.
	var totalSoji100, totalSoji400 int
	var totalSoji100Almonds, totalSoji400Almonds int
	var totalCheese, totalPotato, totalLamb, totalChicken, totalBeef int
	var totalMasala50, totalMasala100 int
	var totalOrdersInScope int

	// Payment + monthly tracking (always computed across ALL orders, regardless
	// of selectedMonth, since the Sales Tracker's monthly breakdown table needs
	// every month to populate its rows).
	type monthStats struct {
		orders      int
		totalSold   float64
		collected   float64
		outstanding float64
	}
	monthly := map[string]*monthStats{} // key: "2026-06"
	var monthKeysInOrder []string       // newest-first, since rows are queried DESC

	paidCount, unpaidCount, dueTodayCount := 0, 0, 0
	todayLong := time.Now().Format("2 January 2006")

	var tableRows string

	for rows.Next() {
		var id int
		var name, phone string
		var total float64
		var soji100, soji400 int
		var soji100Almonds, soji400Almonds bool
		var cheese, potato, lamb, chicken, beef int
		var masala50, masala100 int
		var collectionDate string
		var paid bool
		var paidAt sql.NullString
		var createdAt string

		err := rows.Scan(
			&id, &name, &phone, &total,
			&soji100, &soji100Almonds,
			&soji400, &soji400Almonds,
			&cheese, &potato, &lamb,
			&chicken, &beef,
			&masala50, &masala100,
			&collectionDate, &paid, &paidAt, &createdAt,
		)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}

		// This order's month key, e.g. "2026-06", derived from created_at.
		orderMonthKey := "Unknown"
		if len(createdAt) >= 7 {
			orderMonthKey = createdAt[:7]
		}

		// Production totals only count orders in the selected month (or all
		// orders, if no month filter is set).
		inScope := selectedMonth == "" || selectedMonth == orderMonthKey
		if inScope {
			totalOrdersInScope++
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
		}

		// Payment counters
		if paid {
			paidCount++
		} else {
			unpaidCount++
		}

		// Collection-date-is-today counter. collection_date is stored as free text
		// (e.g. "21 June 2026"), so we compare against today's date in the same
		// "D Month YYYY" style rather than ISO, since that's what's actually stored.
		isToday := strings.TrimSpace(collectionDate) == todayLong
		if isToday {
			dueTodayCount++
		}

		// Monthly rollup, keyed off created_at (when the order was placed),
		// since collection_date is free text and not reliably sortable.
		// Always computed across ALL orders (not scoped to selectedMonth) so the
		// Sales Tracker's monthly breakdown table always has every month in it.
		ms, ok := monthly[orderMonthKey]
		if !ok {
			ms = &monthStats{}
			monthly[orderMonthKey] = ms
			monthKeysInOrder = append(monthKeysInOrder, orderMonthKey)
		}
		ms.orders++
		ms.totalSold += total
		if paid {
			ms.collected += total
		} else {
			ms.outstanding += total
		}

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

		// Collection date badge — highlighted if it matches today.
		todayBadgeClass := ""
		if isToday {
			todayBadgeClass = " is-today"
		}
		collectionLabel := collectionDate
		if strings.TrimSpace(collectionLabel) == "" {
			collectionLabel = "—"
		}
		collectionBadge := fmt.Sprintf(
			`<span class="collection-badge%s"><span class="cb-label">Collect</span><span class="cb-date">%s</span></span>`,
			todayBadgeClass, html.EscapeString(collectionLabel),
		)

		// Paid checkbox — calls /admin/toggle-paid via fetch() in the page script,
		// so the database updates as soon as it's clicked (no save button needed).
		paidChecked := ""
		pillClass := "unpaid"
		pillLabel := "Unpaid"
		if paid {
			paidChecked = " checked"
			pillClass = "paid"
			pillLabel = "✓ Paid"
		}
		rowPaidClass := ""
		if paid {
			rowPaidClass = " is-paid"
		}
		paidToggle := fmt.Sprintf(`
			<label class="paid-toggle">
				<input type="checkbox" class="paid-checkbox" data-order-id="%d"%s onchange="toggleOrderPaid(this)" />
				<span class="paid-status-pill %s">%s</span>
			</label>`, id, paidChecked, pillClass, pillLabel)

		orderNumber := fmt.Sprintf("LR-%04d", id)
		searchText := html.EscapeString(strings.ToLower(name + " " + phone + " " + orderNumber))

		tableRows += fmt.Sprintf(`
		<tr class="order-row%s" data-order-id="%d" data-collection-date-raw="%s" data-search-text="%s">
			<td>
				<div class="td-name">%s</div>
				<div style="font-family:'DM Mono',monospace;font-size:.68rem;color:var(--dust);margin-top:.15rem">%s</div>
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
				%s
			</td>
			<td>
				<div class="td-total">R%.2f</div>
			</td>
			<td>
				%s
			</td>
		</tr>`,
			rowPaidClass, id, html.EscapeString(collectionDate), searchText,
			html.EscapeString(name),
			orderNumber,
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
			collectionBadge,
			total,
			paidToggle,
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

	// Build the month <option> list for the Sales Tracker and Production Totals
	// filters, newest month first (monthKeysInOrder is already newest-first
	// since orders are queried DESC by id). The option matching selectedMonth
	// (from ?month=) is marked selected; if no month was chosen, default to
	// the most recent one.
	monthLabel := func(key string) string {
		t, err := time.Parse("2006-01", key)
		if err != nil {
			return key
		}
		return t.Format("January 2006")
	}
	effectiveMonth := selectedMonth
	if effectiveMonth == "" && len(monthKeysInOrder) > 0 {
		effectiveMonth = monthKeysInOrder[0]
	}
	var monthOptions string
	for _, key := range monthKeysInOrder {
		selected := ""
		if key == effectiveMonth {
			selected = " selected"
		}
		monthOptions += fmt.Sprintf(`<option value="%s"%s>%s</option>`, key, selected, monthLabel(key))
	}
	if monthOptions == "" {
		monthOptions = `<option value="">No orders yet</option>`
	}

	// Build the monthly breakdown table for the Sales Tracker tab. This always
	// shows every month, regardless of which one is selected in the dropdown —
	// the dropdown only changes the headline cards above it.
	var monthlyRows string
	for _, key := range monthKeysInOrder {
		ms := monthly[key]
		highlightStyle := ""
		if key == effectiveMonth {
			highlightStyle = ` style="background:rgba(201,151,58,.08)"`
		}
		monthlyRows += fmt.Sprintf(`
		<tr%s>
			<td class="td-name" style="font-size:.88rem">%s</td>
			<td>%d</td>
			<td class="td-total" style="font-size:.95rem">R%.2f</td>
			<td style="color:var(--paid);font-family:'DM Mono',monospace">R%.2f</td>
			<td style="color:var(--unpaid);font-family:'DM Mono',monospace">R%.2f</td>
		</tr>`,
			highlightStyle, html.EscapeString(monthLabel(key)), ms.orders, ms.totalSold, ms.collected, ms.outstanding,
		)
	}
	if monthlyRows == "" {
		monthlyRows = `<tr><td colspan="5" style="text-align:center;color:var(--dust);font-style:italic;padding:1.5rem">No orders yet.</td></tr>`
	}

	// Figures for the headline cards at the top of Sales Tracker — scoped to
	// effectiveMonth (the selected month, or the most recent one by default).
	var curOrders int
	var curCollected, curOutstanding, curTotalSold float64
	if cur, ok := monthly[effectiveMonth]; ok {
		curOrders = cur.orders
		curCollected = cur.collected
		curOutstanding = cur.outstanding
		curTotalSold = cur.totalSold
	}
	curPaidPercent := 0
	if curTotalSold > 0 {
		curPaidPercent = int((curCollected / curTotalSold) * 100)
	}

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

		"{{STAT_PAID_COUNT}}":                 fmt.Sprintf("%d", paidCount),
		"{{STAT_UNPAID_COUNT}}":               fmt.Sprintf("%d", unpaidCount),
		"{{STAT_DUE_TODAY_COUNT}}":            fmt.Sprintf("%d", dueTodayCount),
		"{{MONTH_FILTER_OPTIONS}}":            monthOptions,
		"{{MONTH_FILTER_OPTIONS_PRODUCTION}}": monthOptions,
		"{{MONTHLY_BREAKDOWN_ROWS}}":          monthlyRows,
		"{{MONTH_ORDERS_COUNT}}":              fmt.Sprintf("%d", curOrders),
		"{{MONTH_ORDERS_SUB}}":                fmt.Sprintf("%d total this period", curOrders),
		"{{MONTH_REVENUE_COLLECTED}}":         fmt.Sprintf("R%.2f", curCollected),
		"{{MONTH_REVENUE_OUTSTANDING}}":       fmt.Sprintf("R%.2f", curOutstanding),
		"{{MONTH_PAID_PERCENT}}":              fmt.Sprintf("%d", curPaidPercent),
		"{{SALES_LAST_UPDATED}}":              "",
		"{{STAT_ORDERS_PROD}}":                fmt.Sprintf("%d", totalOrdersInScope),
	}

	for placeholder, value := range replacements {
		page = strings.ReplaceAll(page, placeholder, value)
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(page))
}