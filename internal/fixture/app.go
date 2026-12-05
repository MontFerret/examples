package fixture

import (
	"fmt"
	"html"
	"net/http"
	"strconv"
	"strings"
)

// Synthetic credentials for the session example. They protect nothing.
const (
	demoUser     = "demo"
	demoPassword = "demo-password"
	demoSession  = "fixture-session-1"
)

func (s *Server) appRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /app/signup", signup)
	mux.HandleFunc("POST /app/login", login)
	mux.HandleFunc("GET /app/account", account)
	mux.HandleFunc("GET /app/logout", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "session", Value: "", Path: "/app", MaxAge: -1})
		http.Redirect(w, r, "/app/login.html", http.StatusSeeOther)
	})
	mux.HandleFunc("GET /api/store", store)
}

func page(w http.ResponseWriter, code int, title, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	fmt.Fprintf(w, "<!doctype html>\n<html lang=\"en\">\n<head><meta charset=\"utf-8\"><title>%s</title></head>\n<body>\n%s\n</body>\n</html>\n", html.EscapeString(title), body)
}

func signup(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	topics := r.PostForm["topics"]
	items := make([]string, 0, len(topics))
	for _, topic := range topics {
		items = append(items, "<li class=\"topic\">"+html.EscapeString(topic)+"</li>")
	}
	page(w, http.StatusOK, "Welcome", fmt.Sprintf(
		"<h1>Welcome, <span id=\"name\">%s</span></h1>\n<p>Plan: <span id=\"plan\">%s</span></p>\n<p>Email: <span id=\"email\">%s</span></p>\n<ul id=\"topics\">%s</ul>",
		html.EscapeString(r.PostFormValue("name")), html.EscapeString(r.PostFormValue("plan")),
		html.EscapeString(r.PostFormValue("email")), strings.Join(items, "")))
}

func login(w http.ResponseWriter, r *http.Request) {
	if r.PostFormValue("username") != demoUser || r.PostFormValue("password") != demoPassword {
		page(w, http.StatusUnauthorized, "Sign in failed", "<h1>Sign in failed</h1><p class=\"error\">Unknown user or wrong password.</p>")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "session", Value: demoSession, Path: "/app", HttpOnly: true, SameSite: http.SameSiteLaxMode})
	http.Redirect(w, r, "/app/account", http.StatusSeeOther)
}

func account(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("session")
	if err != nil || cookie.Value != demoSession {
		http.Redirect(w, r, "/app/login.html", http.StatusSeeOther)
		return
	}
	theme := "light"
	if c, err := r.Cookie("theme"); err == nil && c.Value != "" {
		theme = c.Value
	}
	page(w, http.StatusOK, "Your account", fmt.Sprintf(
		"<h1>Your account</h1>\n<p>Signed in as <span id=\"user\">%s</span></p>\n<p>Theme: <span id=\"theme\">%s</span></p>\n<a id=\"logout\" href=\"/app/logout\">Sign out</a>",
		demoUser, html.EscapeString(theme)))
}

type storeItem struct {
	SKU          string `json:"sku"`
	Name         string `json:"name"`
	Category     string `json:"category"`
	Price        string `json:"price"`
	WasPrice     string `json:"wasPrice,omitempty"`
	Availability string `json:"availability"`
}

// The storefront lists display strings, as a real shop page would. Two
// products appear twice: once as a promotion and once in their normal place.
var storeItems = []storeItem{
	{"KB-01", "Mechanical keyboard", "peripherals", "$89.50", "", "In stock"},
	{"MS-02", "Wireless mouse", "peripherals", "$24.99", "", "Sold out"},
	{"MN-03", "27-inch monitor", "displays", "$1,279.00", "", "3 left"},
	{"HD-05", "Studio headset", "audio", "129.00 USD", "", "In stock"},
	{"CB-04", "USB-C cable", "accessories", "$9.75", "", "In stock"},
	{"LP-07", "Laptop stand", "accessories", "$39.00", "$49.00", "In stock"},
	{"KB-01", "Mechanical keyboard", "peripherals", "$89.50", "", "In stock"},
	{"DK-06", "Docking station", "accessories", "Price on request", "", "Backorder"},
	{"MN-04", "Gaming monitor", "displays", "$449", "", "2 left"},
	{"WB-08", "Webcam", "peripherals", "$59.00", "", "In stock"},
	{"SP-09", "Desk speakers", "audio", "$79.90", "", "Sold out"},
	{"HD-05", "Studio headset", "audio", "129.00 USD", "", "In stock"},
}

func store(w http.ResponseWriter, r *http.Request) {
	const size = 3
	category := r.URL.Query().Get("category")
	matched := make([]storeItem, 0, len(storeItems))
	for _, item := range storeItems {
		if category == "" || category == "all" || item.Category == category {
			matched = append(matched, item)
		}
	}
	pages := max(1, (len(matched)+size-1)/size)
	page, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil || page < 1 {
		page = 1
	}
	start := min((page-1)*size, len(matched))
	end := min(start+size, len(matched))
	writeJSON(w, http.StatusOK, map[string]any{"items": matched[start:end], "page": page, "pages": pages, "total": len(matched)})
}
