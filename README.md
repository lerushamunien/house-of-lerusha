# House of Lerusha

A small e-commerce web app for a family-run food business — samoosas, soji, and masala. Customers browse products, place orders for collection, and leave reviews; the owner manages everything through a built-in admin dashboard.

## Tech Stack

- **Backend:** Go (standard library `net/http`)
- **Database:** SQLite (`github.com/mattn/go-sqlite3`)
- **Frontend:** Server-rendered HTML templates + vanilla CSS/JS

## Getting Started

```bash
go run .
```

The server starts on [http://localhost:8080](http://localhost:8080).

> Requires CGO enabled for the SQLite driver (default on most setups).

## Project Structure

```
HouseOfLerusha/
│
├── main.go               # Entry point — routes & static file serving
├── order.go              # Order placement logic
├── reviews.go            # Review submission & API
├── admin.go              # Admin dashboard handlers
├── db.go                 # Database setup
├── email.go              # Confirmation emails
├── misc.go               # Shared helpers
│
├── web/
│   ├── assets/
│   │   ├── images/       # Product photos, hero images
│   │   ├── icons/        # Social media icons, logos
│   │   └── fonts/        # Custom fonts (if any)
│   ├── css/
│   │   ├── style.css     # Main stylesheet
│   │   └── adminreviews.css
│   ├── js/
│   │   └── theme.js      # Shared theme script (mehndi bg, garland toran)
│   └── templates/        # HTML templates served by Go
│       ├── index.html    # Homepage
│       ├── order.html
│       ├── products.html
│       ├── reviews.html
│       ├── leave-a-review.html
│       ├── confirmation.html
│       ├── admindashboard.html
│       └── adminreviews.html
│
├── .gitignore
└── README.md
```

All static assets are served under the `/web/` URL prefix by `main.go`, e.g. `/web/css/style.css`.

## Key Routes

| Route | Purpose |
|---|---|
| `/` | Homepage |
| `/order` | Place an order |
| `/products` | Product listing |
| `/leave-a-review` | Review form |
| `/view-reviews` | Public reviews page |
| `/api/reviews` | Reviews JSON API |
| `/admin` | Admin dashboard |

## Notes

- `orders.db` is runtime data and is git-ignored — don't commit it.
- The shared theme script (`web/js/theme.js`) injects the mehndi background and marigold garland on every page; include it near the end of `<body>`:
  ```html
  <script src="web/js/theme.js"></script>
  ```
