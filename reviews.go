package main

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"os"
	"strings"
)

func reviewsHandler(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, "web/templates/leave-a-review.html")
}

func viewAllReviewsHandler(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, "web/templates/reviews.html")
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

// adminReviewsHandler renders the /admin/reviews approval page. Reads from
// web/templates/adminreviews.html (styled via web/static/adminreviews.css)
// rather than building a full HTML document inline, matching the pattern
// used by every other page in the app.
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
			prodLines += fmt.Sprintf(`<div class="review-product-line">%s <span class="stars">%s</span></div>`,
				html.EscapeString(p.Name), ps)
		}

		emailStr := ""
		if email != "" {
			emailStr = fmt.Sprintf(`· %s`, html.EscapeString(email))
		}

		actionBtns := ""
		statusBadge := `<span class="review-status-badge approved">✓ APPROVED</span>`
		if approved == 0 {
			pendingCount++
			statusBadge = `<span class="review-status-badge pending">⏳ PENDING</span>`
			actionBtns = fmt.Sprintf(`
                <div class="review-action-buttons">
                    <form method="POST" action="/admin/reviews">
                        <input type="hidden" name="action" value="approve"/>
                        <input type="hidden" name="id" value="%d"/>
                        <button type="submit" class="approve-btn">✓ Approve</button>
                    </form>
                    <form method="POST" action="/admin/reviews">
                        <input type="hidden" name="action" value="reject"/>
                        <input type="hidden" name="id" value="%d"/>
                        <button type="submit" class="reject-btn" onclick="return confirm('Delete this review?')">✕ Reject</button>
                    </form>
                </div>`, id, id)
		}

		card := fmt.Sprintf(`
        <div class="review-card">
            <div class="review-card-header">
                <div>
                    <div class="review-card-name">%s <span class="review-card-email">%s</span></div>
                    <div class="review-card-date">%s</div>
                </div>
                <div class="review-card-rating-row">
                    <span class="review-card-stars">%s</span> %s
                </div>
            </div>
            <div class="review-card-title">"%s"</div>
            <div class="review-card-comment">%s</div>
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
		pendingHTML = `<p class="review-empty-note">No pending reviews ✦</p>`
	}
	if approvedHTML == "" {
		approvedHTML = `<p class="review-empty-note">No approved reviews yet.</p>`
	}

	pendingLabel := "Pending Approval"
	if pendingCount > 0 {
		pendingLabel = fmt.Sprintf(`Pending Approval <span class="review-pending-count">%d</span>`, pendingCount)
	}

	tmplBytes, err := os.ReadFile("web/templates/adminreviews.html")
	if err != nil {
		http.Error(w, "admin reviews template missing: "+err.Error(), 500)
		return
	}
	page := string(tmplBytes)
	page = strings.ReplaceAll(page, "{{PENDING_LABEL}}", pendingLabel)
	page = strings.ReplaceAll(page, "{{PENDING_HTML}}", pendingHTML)
	page = strings.ReplaceAll(page, "{{APPROVED_HTML}}", approvedHTML)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(page))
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