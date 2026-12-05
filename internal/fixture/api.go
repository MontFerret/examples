package fixture

import (
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type user struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Role   string `json:"role"`
	Team   string `json:"team"`
	Active bool   `json:"active"`
	Joined string `json:"joined"`
}

type orderLine struct {
	SKU       string  `json:"sku"`
	Quantity  int     `json:"quantity"`
	UnitPrice float64 `json:"unitPrice"`
}

type order struct {
	ID     string      `json:"id"`
	UserID int         `json:"userId"`
	Status string      `json:"status"`
	Placed string      `json:"placed"`
	Lines  []orderLine `json:"lines"`
}

type product struct {
	SKU      string  `json:"sku"`
	Name     string  `json:"name"`
	Category string  `json:"category"`
	Price    float64 `json:"price"`
	Stock    int     `json:"stock"`
}

var users = []user{
	{1, "Ada Lovelace", "ada@example.test", "admin", "research", true, "2023-01-15"},
	{2, "Brian Kernighan", "brian@example.test", "engineer", "platform", true, "2023-03-02"},
	{3, "Chen Wei", "chen@example.test", "engineer", "research", false, "2023-06-20"},
	{4, "Dana Scott", "dana@example.test", "analyst", "platform", true, "2024-02-11"},
	{5, "Eve Torres", "eve@example.test", "engineer", "platform", true, "2024-05-30"},
	{6, "Farid Haddad", "farid@example.test", "analyst", "research", true, "2024-09-08"},
}

var products = []product{
	{"KB-01", "Mechanical keyboard", "peripherals", 89.5, 14},
	{"MS-02", "Wireless mouse", "peripherals", 24.99, 0},
	{"MN-03", "27-inch monitor", "displays", 279, 6},
	{"HD-05", "Studio headset", "audio", 129, 3},
	{"CB-04", "USB-C cable", "accessories", 9.75, 120},
}

var orders = []order{
	{"o-100", 1, "shipped", "2024-04-02", []orderLine{{"KB-01", 1, 89.5}, {"CB-04", 3, 9.75}}},
	{"o-101", 2, "shipped", "2024-04-05", []orderLine{{"MN-03", 2, 279}}},
	{"o-102", 1, "cancelled", "2024-04-07", []orderLine{{"HD-05", 1, 129}}},
	{"o-103", 4, "pending", "2024-04-09", []orderLine{{"MS-02", 2, 24.99}, {"CB-04", 1, 9.75}}},
	{"o-104", 5, "shipped", "2024-04-10", []orderLine{{"HD-05", 1, 129}, {"KB-01", 1, 84.5}}},
	{"o-105", 1, "pending", "2024-04-12", []orderLine{{"MN-03", 1, 279}}},
}

func (s *Server) apiRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/users", listUsers)
	mux.HandleFunc("GET /api/users/{id}", getUser)
	mux.HandleFunc("GET /api/users/{id}/orders", userOrders)
	mux.HandleFunc("GET /api/products", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, products)
	})
	mux.HandleFunc("GET /api/products/{sku}", getProduct)
	mux.HandleFunc("GET /api/empty", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"items": []any{}, "page": 1, "pages": 0, "total": 0, "next": nil})
	})
	mux.HandleFunc("GET /api/malformed", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"items": [{"id": 1, "name": "Ada"}, {"id": 2, "name": `)
	})
	mux.HandleFunc("GET /api/headers", echoHeaders)
	mux.HandleFunc("POST /api/echo", echoRequest)
	mux.HandleFunc("PUT /api/echo", echoRequest)
	mux.HandleFunc("GET /api/status/{code}", status)
	mux.HandleFunc("POST /api/orders", createOrder)
	mux.HandleFunc("GET /api/flaky/{key}", s.flakyResource)
	mux.HandleFunc("GET /api/slow", slow)
	mux.HandleFunc("GET /api/redirect", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/api/users/1", http.StatusFound)
	})
	mux.HandleFunc("GET /api/report", negotiate)
	mux.HandleFunc("GET /api/report.txt", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		io.WriteString(w, reportText)
	})
	mux.HandleFunc("GET /api/pixel.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write(pixelPNG)
	})
	mux.HandleFunc("GET /api/feed", feed)
}

func listUsers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	matched := make([]user, 0, len(users))
	for _, u := range users {
		if role := q.Get("role"); role != "" && u.Role != role {
			continue
		}
		if team := q.Get("team"); team != "" && u.Team != team {
			continue
		}
		if active := q.Get("active"); active != "" && strconv.FormatBool(u.Active) != active {
			continue
		}
		if search := strings.ToLower(q.Get("q")); search != "" && !strings.Contains(strings.ToLower(u.Name), search) {
			continue
		}
		matched = append(matched, u)
	}

	page, limit := intParam(q, "page", 1), intParam(q, "limit", 2)
	if page < 1 || limit < 1 || limit > 50 {
		writeError(w, http.StatusBadRequest, "invalid_paging", "page must be >= 1 and limit between 1 and 50")
		return
	}

	pages := (len(matched) + limit - 1) / limit
	start := min((page-1)*limit, len(matched))
	end := min(start+limit, len(matched))

	var next any
	if page < pages {
		nextQuery := cloneQuery(q)
		nextQuery.Set("page", strconv.Itoa(page+1))
		nextQuery.Set("limit", strconv.Itoa(limit))
		next = "/api/users?" + nextQuery.Encode()
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items": matched[start:end],
		"page":  page,
		"pages": pages,
		"total": len(matched),
		"next":  next,
	})
}

func getUser(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	for _, u := range users {
		if err == nil && u.ID == id {
			writeJSON(w, http.StatusOK, u)
			return
		}
	}
	writeError(w, http.StatusNotFound, "not_found", "user "+r.PathValue("id")+" does not exist")
}

func userOrders(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	result := make([]order, 0)
	for _, o := range orders {
		if o.UserID == id {
			result = append(result, o)
		}
	}
	writeJSON(w, http.StatusOK, result)
}

func getProduct(w http.ResponseWriter, r *http.Request) {
	for _, p := range products {
		if p.SKU == r.PathValue("sku") {
			writeJSON(w, http.StatusOK, p)
			return
		}
	}
	writeError(w, http.StatusNotFound, "not_found", "product "+r.PathValue("sku")+" does not exist")
}

// echoHeaders returns the request headers that the examples set, so the
// result does not depend on client defaults such as User-Agent.
func echoHeaders(w http.ResponseWriter, r *http.Request) {
	headers := map[string]string{}
	for _, name := range []string{"Accept", "Authorization", "X-Request-Id", "X-Client"} {
		if value := r.Header.Get(name); value != "" {
			headers[name] = value
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"method": r.Method, "headers": headers})
}

// echoRequest describes the decoded body so the examples can show how each
// encoding reached the server.
func echoRequest(w http.ResponseWriter, r *http.Request) {
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "unreadable_body", err.Error())
		return
	}

	response := map[string]any{
		"method":      r.Method,
		"contentType": mediaType,
		"query":       flatten(r.URL.Query()),
	}

	switch mediaType {
	case "application/json":
		var body any
		if err := json.Unmarshal(raw, &body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body is not valid JSON")
			return
		}
		response["json"] = body
	case "application/x-www-form-urlencoded":
		form, err := url.ParseQuery(string(raw))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_form", err.Error())
			return
		}
		response["form"] = flatten(form)
	default:
		response["text"] = string(raw)
	}

	writeJSON(w, http.StatusOK, response)
}

// createOrder validates a JSON order. It is the non-idempotent operation
// that the retry example must not repeat.
func createOrder(w http.ResponseWriter, r *http.Request) {
	var request struct {
		UserID int         `json:"userId"`
		Lines  []orderLine `json:"lines"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "request body is not valid JSON")
		return
	}

	var problems []string
	if request.UserID < 1 || request.UserID > len(users) {
		problems = append(problems, "userId does not exist")
	}
	if len(request.Lines) == 0 {
		problems = append(problems, "lines must not be empty")
	}
	total := 0.0
	for i, line := range request.Lines {
		price := -1.0
		for _, p := range products {
			if p.SKU == line.SKU {
				price = p.Price
			}
		}
		if price < 0 {
			problems = append(problems, fmt.Sprintf("lines[%d].sku is unknown", i))
		}
		if line.Quantity < 1 {
			problems = append(problems, fmt.Sprintf("lines[%d].quantity must be positive", i))
		}
		total += price * float64(line.Quantity)
	}
	if len(problems) > 0 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "validation_failed", "problems": problems})
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{"id": "o-200", "userId": request.UserID, "status": "pending", "total": total})
}

func status(w http.ResponseWriter, r *http.Request) {
	code, err := strconv.Atoi(r.PathValue("code"))
	if err != nil || code < 200 || code > 599 {
		writeError(w, http.StatusBadRequest, "invalid_status", "status must be between 200 and 599")
		return
	}
	if code < 300 {
		writeJSON(w, code, map[string]any{"ok": true})
		return
	}
	writeError(w, code, strings.ToLower(strings.ReplaceAll(http.StatusText(code), " ", "_")), http.StatusText(code))
}

// flakyResource fails with 503 the first `fail` times a key is requested and
// then succeeds. Request counters let tests check how many attempts were made.
func (s *Server) flakyResource(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	fail := intParam(r.URL.Query(), "fail", 2)

	s.mu.Lock()
	s.flaky[key]++
	attempt := s.flaky[key]
	s.mu.Unlock()

	if attempt <= fail {
		w.Header().Set("Retry-After", "0")
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "unavailable", "attempt": attempt})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"key": key, "attempt": attempt, "value": "ready"})
}

// slow waits for ms milliseconds or until the client goes away.
func slow(w http.ResponseWriter, r *http.Request) {
	delay := time.Duration(intParam(r.URL.Query(), "ms", 1000)) * time.Millisecond
	select {
	case <-time.After(delay):
		writeJSON(w, http.StatusOK, map[string]any{"waitedMs": delay.Milliseconds()})
	case <-r.Context().Done():
	}
}

const reportText = "Quarterly report\nOrders: 6\nRevenue: 1312.47\n"

var reportJSON = map[string]any{"title": "Quarterly report", "orders": 6, "revenue": 1312.47}

// negotiate picks a representation from the Accept header.
func negotiate(w http.ResponseWriter, r *http.Request) {
	accept := r.Header.Get("Accept")
	w.Header().Set("Vary", "Accept")
	switch {
	case strings.Contains(accept, "application/json"):
		writeJSON(w, http.StatusOK, reportJSON)
	case strings.Contains(accept, "text/plain"):
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		io.WriteString(w, reportText)
	case strings.Contains(accept, "text/csv"):
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		io.WriteString(w, "title,orders,revenue\nQuarterly report,6,1312.47\n")
	default:
		writeError(w, http.StatusNotAcceptable, "not_acceptable", "supported types: application/json, text/plain, text/csv")
	}
}

// feedItems backs infinite scrolling. Page boundaries overlap by one item so
// clients have to deduplicate.
var feedItems = []map[string]any{
	{"id": "p1", "title": "Ferret 2 released"},
	{"id": "p2", "title": "Query expressions explained"},
	{"id": "p3", "title": "Writing a REST client in FQL"},
	{"id": "p4", "title": "Waiting for dynamic content"},
	{"id": "p5", "title": "Scraping tables into records"},
	{"id": "p6", "title": "Robots.txt for crawler authors"},
	{"id": "p7", "title": "Streaming large sitemaps"},
	{"id": "p8", "title": "Testing with fixture servers"},
}

func feed(w http.ResponseWriter, r *http.Request) {
	const size = 3
	page := intParam(r.URL.Query(), "page", 1)
	start := (page - 1) * (size - 1)
	if page < 1 || start >= len(feedItems) {
		writeJSON(w, http.StatusOK, map[string]any{"items": []any{}, "more": false})
		return
	}
	end := min(start+size, len(feedItems))
	writeJSON(w, http.StatusOK, map[string]any{"items": feedItems[start:end], "more": end < len(feedItems)})
}

func writeJSON(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, code int, kind, message string) {
	writeJSON(w, code, map[string]any{"error": kind, "message": message, "status": code})
}

func intParam(q url.Values, name string, fallback int) int {
	value, err := strconv.Atoi(q.Get(name))
	if err != nil {
		return fallback
	}
	return value
}

func cloneQuery(q url.Values) url.Values {
	clone := url.Values{}
	for _, key := range []string{"role", "team", "active", "q"} {
		if value := q.Get(key); value != "" {
			clone.Set(key, value)
		}
	}
	return clone
}

func flatten(values url.Values) map[string]any {
	result := make(map[string]any, len(values))
	for key, list := range values {
		if len(list) == 1 {
			result[key] = list[0]
		} else {
			result[key] = list
		}
	}
	return result
}

// pixelPNG is a valid 1x1 transparent PNG.
var pixelPNG = []byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d,
	0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, 0x89, 0x00, 0x00, 0x00,
	0x0d, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9c, 0x63, 0x60, 0x00, 0x02, 0x00,
	0x00, 0x05, 0x00, 0x01, 0xe9, 0xfa, 0xdc, 0xd8, 0x00, 0x00, 0x00, 0x00,
	0x49, 0x45, 0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
}
