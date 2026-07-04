package main

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"os"
	"strings"
)

// orderHandler serves the order form (GET) or hands off to submitOrderHandler
// (POST), since the frontend's "place order" button posts to the same /order
// path that the page itself is served from.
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

// submitOrderHandler saves a new order, then sends two different emails:
// one internal summary to Lerusha, and one warmer confirmation to the
// customer. The order is saved to the database FIRST so both emails can
// reference a real order number (its database ID) — see the comment above
// the INSERT below for why that ordering matters.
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

	// Build a list of only the items actually ordered — no zero-quantity lines.
	type orderLine struct {
		label string
		qty   int
	}
	var lines []orderLine
	if soji100 > 0 {
		label := "Soji 100ml"
		if soji100Almonds {
			label += " (with almonds)"
		}
		lines = append(lines, orderLine{label, soji100})
	}
	if soji400 > 0 {
		label := "Soji 400ml"
		if soji400Almonds {
			label += " (with almonds)"
		}
		lines = append(lines, orderLine{label, soji400})
	}
	if samoosaCheese > 0 {
		lines = append(lines, orderLine{"Sweetcorn & Cheese Samoosas (doz)", samoosaCheese})
	}
	if samoosaPotato > 0 {
		lines = append(lines, orderLine{"Potato Samoosas (doz)", samoosaPotato})
	}
	if samoosaLamb > 0 {
		lines = append(lines, orderLine{"Lamb Mince Samoosas (doz)", samoosaLamb})
	}
	if samoosaChicken > 0 {
		lines = append(lines, orderLine{"Chicken Mince Samoosas (doz)", samoosaChicken})
	}
	if samoosaBeef > 0 {
		lines = append(lines, orderLine{"Beef Mince Samoosas (doz)", samoosaBeef})
	}
	if masala50 > 0 {
		lines = append(lines, orderLine{"All-in-One Masala 50g", masala50})
	}
	if masala100 > 0 {
		lines = append(lines, orderLine{"All-in-One Masala 100g", masala100})
	}

	// Which collection dates are actually relevant to this order (skip a
	// category's date if nothing from that category was ordered).
	var collectionLines []string
	if soji100 > 0 || soji400 > 0 {
		collectionLines = append(collectionLines, fmt.Sprintf("Soji: %s", displayDate(dateSoji)))
	}
	if samoosaCheese > 0 || samoosaPotato > 0 || samoosaLamb > 0 || samoosaChicken > 0 || samoosaBeef > 0 {
		collectionLines = append(collectionLines, fmt.Sprintf("Samoosas: %s", displayDate(dateSamoosa)))
	}
	if masala50 > 0 || masala100 > 0 {
		collectionLines = append(collectionLines, fmt.Sprintf("Masala: %s", displayDate(dateMasala)))
	}

	// Plain-text bullet list of items, shared by both emails so the order
	// details themselves never go out of sync between the two.
	var itemsBlock strings.Builder
	for _, ln := range lines {
		itemsBlock.WriteString(fmt.Sprintf("  • %s × %d\n", ln.label, ln.qty))
	}
	if itemsBlock.Len() == 0 {
		itemsBlock.WriteString("  (no items — please check the order)\n")
	}

	collectionBlock := strings.Join(collectionLines, "\n  ")
	if collectionBlock == "" {
		collectionBlock = "To be announced"
	}

	notesLine := ""
	if strings.TrimSpace(body.Notes) != "" {
		notesLine = fmt.Sprintf("\nNotes from customer: %s\n", body.Notes)
	}

	// Save the order FIRST so we have a real database ID to use as the order
	// number in both emails below. (Sending the emails before the insert
	// would mean the order number could refer to a row that doesn't exist
	// yet — or never will, if the insert then failed.)
	res, err := db.Exec(`INSERT INTO orders (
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
		http.Error(w, "could not save order: "+err.Error(), 500)
		return
	}

	orderID, err := res.LastInsertId()
	if err != nil {
		// Extremely unlikely with SQLite, but if we somehow can't get the ID,
		// don't block the order — just fall back to a placeholder so the
		// emails still go out.
		fmt.Println("Warning: could not read new order ID:", err)
		orderID = 0
	}
	orderNumber := fmt.Sprintf("LR-%04d", orderID) // e.g. LR-0042

	// --- Internal email — sent to Lerusha, functional and easy to scan. ---
	internalMsg := fmt.Sprintf(`New order received — %s

Customer: %s
Phone:    %s
Email:    %s

Items ordered:
%s
Collection:
  %s
%s
Total: R%.2f

Payment is collected in person — mark this order as paid on the admin dashboard once received.
`,
		orderNumber,
		body.Name, body.Phone, body.Email,
		itemsBlock.String(),
		collectionBlock,
		notesLine,
		body.Total,
	)

	fmt.Println(internalMsg)
	sendEmail("lerushisonfire3@gmail.com", fmt.Sprintf("New Order %s — %s (R%.2f)", orderNumber, body.Name, body.Total), internalMsg)

	// --- Customer email — warmer tone, no internal-only phrasing, same items. ---
	firstName := body.Name
	if sp := strings.Fields(body.Name); len(sp) > 0 {
		firstName = sp[0]
	}
	customerMsg := fmt.Sprintf(`Hi %s,

Thank you so much for your order with House of Lerusha! 🌹 We're so grateful for your support and can't wait for you to enjoy it.

Your order number is %s — please keep this handy in case you need to get in touch about your order.

Here's what you ordered:
%s
Collection date(s):
  %s

Total: R%.2f (payable on collection)

We'll be in touch closer to the time with collection details. If anything about your order needs to change, just reply to this email or give us a call and quote your order number above.

With love,
House of Lerusha`,
		firstName,
		orderNumber,
		itemsBlock.String(),
		collectionBlock,
		body.Total,
	)

	sendEmail(body.Email, fmt.Sprintf("Your Order %s is Confirmed! 🌹 House of Lerusha", orderNumber), customerMsg)

	w.WriteHeader(http.StatusOK)
}