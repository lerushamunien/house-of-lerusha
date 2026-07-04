package main

import (
	"database/sql"
	"log"
	"strings"
)

// setupDatabase creates all tables if they don't exist yet, and migrates
// older orders.db files that are missing newer columns (paid, paid_at,
// created_at, and the per-category collection dates). Called once from
// main() on startup, before any routes are registered.
func setupDatabase() {
	_, err := db.Exec(`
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
    notes TEXT,
    paid BOOLEAN DEFAULT 0,
    paid_at DATETIME,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);`
	_, err = db.Exec(createOrdersTable)
	if err != nil {
		log.Fatal(err)
	}

	// Migrate: add columns if they don't exist yet (older DB files won't have these).
	// SQLite doesn't support IF NOT EXISTS on ALTER TABLE, so we check the table's
	// actual schema via PRAGMA table_info first. (A SELECT-and-check-the-error
	// approach doesn't work reliably here: if the table is empty, Scan returns
	// "no rows in result set" instead of a column error, so a missing column on
	// an empty table would never get added.)
	existingCols := map[string]bool{}
	pragmaRows, pragmaErr := db.Query(`PRAGMA table_info(orders)`)
	if pragmaErr != nil {
		log.Fatal(pragmaErr)
	}
	for pragmaRows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := pragmaRows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			log.Fatal(err)
		}
		existingCols[name] = true
	}
	pragmaRows.Close()

	migrateCols := []struct{ col, def string }{
		{"collection_date_soji", "TEXT DEFAULT ''"},
		{"collection_date_masala", "TEXT DEFAULT ''"},
		{"collection_date_samoosa", "TEXT DEFAULT ''"},
		{"paid", "BOOLEAN DEFAULT 0"},
		{"paid_at", "DATETIME"},
		{"created_at", "DATETIME DEFAULT CURRENT_TIMESTAMP"},
	}
	for _, m := range migrateCols {
		if !existingCols[m.col] {
			_, alterErr := db.Exec(`ALTER TABLE orders ADD COLUMN ` + m.col + ` ` + m.def)
			if alterErr != nil {
				log.Printf("Warning: could not add column %s: %v", m.col, alterErr)
			} else {
				log.Printf("Added missing column to orders table: %s", m.col)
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
}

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