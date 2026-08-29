package main

import (
	"html/template"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func init() {
	// Initialize appLog for tests if not already initialized
	if appLog == nil {
		appLog = log.New(os.Stdout, "[TEST] ", log.Ldate|log.Ltime)
	}
	// Initialize demo users for testing
	if len(users) == 0 {
		users = map[string]User{
			"dapo": {
				Username:  "dapo",
				Password:  "welcome+1",
				FirstName: "Dapo",
				LastName:  "",
				Balance:   25430.50,
				AccountNo: "1234567890",
			},
		}
	}
	// Initialize templates for testing
	if tmpl == nil {
		var err error
		tmpl, err = template.New("").Funcs(template.FuncMap{
			"initials": initials,
			"fullName": fullName,
		}).ParseGlob("templates/*.html")
		if err != nil {
			// If templates can't be loaded, create a dummy template for dashboard tests
			tmpl = template.New("dashboard")
			tmpl, _ = tmpl.New("dashboard.html").Parse("<html>{{.User.Username}}</html>")
		}
	}
}

// TestFormatCurrency tests currency formatting with various inputs
func TestFormatCurrency(t *testing.T) {
	tests := []struct {
		name  string
		input float64
		want  string
	}{
		{name: "positive", input: 25430.5, want: "$25,430.50"},
		{name: "negative", input: -1200.25, want: "-$1,200.25"},
		{name: "zero", input: 0, want: "$0.00"},
		{name: "large amount", input: 1234567.89, want: "$1,234,567.89"},
		{name: "small amount", input: 10.5, want: "$10.50"},
		{name: "negative small", input: -50.5, want: "-$50.50"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formatCurrency(tt.input)
			if got != tt.want {
				t.Fatalf("formatCurrency(%v) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

// TestInitials tests name initials generation
func TestInitials(t *testing.T) {
	tests := []struct {
		name      string
		firstName string
		lastName  string
		want      string
	}{
		{name: "full name", firstName: "Dapo", lastName: "Smith", want: "DS"},
		{name: "first only", firstName: "John", lastName: "", want: "J"},
		{name: "last only", firstName: "", lastName: "Smith", want: "S"},
		{name: "both empty", firstName: "", lastName: "", want: ""},
		{name: "lowercase", firstName: "jane", lastName: "doe", want: "JD"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := initials(tt.firstName, tt.lastName)
			if got != tt.want {
				t.Fatalf("initials(%q, %q) = %q, want %q", tt.firstName, tt.lastName, got, tt.want)
			}
		})
	}
}

// TestFullName tests name concatenation
func TestFullName(t *testing.T) {
	tests := []struct {
		name      string
		firstName string
		lastName  string
		want      string
	}{
		{name: "full name", firstName: "John", lastName: "Doe", want: "John Doe"},
		{name: "no last name", firstName: "John", lastName: "", want: "John"},
		{name: "single name", firstName: "Madonna", lastName: "", want: "Madonna"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := fullName(tt.firstName, tt.lastName)
			if got != tt.want {
				t.Fatalf("fullName(%q, %q) = %q, want %q", tt.firstName, tt.lastName, got, tt.want)
			}
		})
	}
}

// TestClientIP tests IP extraction from headers
func TestClientIP(t *testing.T) {
	tests := []struct {
		name       string
		xForwarded string
		remoteAddr string
		want       string
	}{
		{name: "with X-Forwarded-For", xForwarded: "192.168.1.1", remoteAddr: "10.0.0.1:8080", want: "192.168.1.1"},
		{name: "multiple proxies", xForwarded: "192.168.1.1, 10.0.0.1", remoteAddr: "10.0.0.2:8080", want: "192.168.1.1"},
		{name: "no X-Forwarded-For", xForwarded: "", remoteAddr: "10.0.0.1:8080", want: "10.0.0.1:8080"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.xForwarded != "" {
				req.Header.Set("X-Forwarded-For", tt.xForwarded)
			}
			req.RemoteAddr = tt.remoteAddr
			got := clientIP(req)
			if got != tt.want {
				t.Fatalf("clientIP() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestGenerateToken tests token generation
func TestGenerateToken(t *testing.T) {
	token1, err := generateToken()
	if err != nil {
		t.Fatalf("generateToken() failed: %v", err)
	}
	if token1 == "" {
		t.Fatal("generateToken() returned empty token")
	}

	token2, err := generateToken()
	if err != nil {
		t.Fatalf("generateToken() failed: %v", err)
	}

	// Tokens should be different (cryptographically unique)
	if token1 == token2 {
		t.Fatal("generateToken() returned duplicate tokens")
	}

	// Token should be hex-encoded (64 chars for 32 bytes)
	if len(token1) != 64 {
		t.Fatalf("generateToken() token length = %d, want 64", len(token1))
	}
}

// TestGetSessionExpired tests expired session detection
func TestGetSessionExpired(t *testing.T) {
	token := "expired-token"
	mu.Lock()
	sessions[token] = Session{Username: "dapo", ExpiresAt: time.Now().Add(-1 * time.Hour)}
	mu.Unlock()
	defer func() {
		mu.Lock()
		delete(sessions, token)
		mu.Unlock()
	}()

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: "session_token", Value: token})

	_, ok := getSession(req)
	if ok {
		t.Fatal("getSession() should return false for expired session")
	}
}

// TestGetSessionValid tests valid session retrieval
func TestGetSessionValid(t *testing.T) {
	token := "valid-token"
	mu.Lock()
	sessions[token] = Session{Username: "dapo", ExpiresAt: time.Now().Add(time.Hour)}
	mu.Unlock()
	defer func() {
		mu.Lock()
		delete(sessions, token)
		mu.Unlock()
	}()

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: "session_token", Value: token})

	user, ok := getSession(req)
	if !ok {
		t.Fatal("getSession() should return true for valid session")
	}
	if user.Username != "dapo" {
		t.Fatalf("getSession() username = %q, want %q", user.Username, "dapo")
	}
}

// TestGetSessionNoToken tests missing session token
func TestGetSessionNoToken(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	_, ok := getSession(req)
	if ok {
		t.Fatal("getSession() should return false when no session token")
	}
}

// TestLookupHandlerUnauthorized tests lookup without authentication
func TestLookupHandlerUnauthorized(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/lookup?account=0987654321", nil)
	rr := httptest.NewRecorder()

	lookupHandler(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusUnauthorized)
	}
}

// TestLookupHandlerValidAccount tests successful account lookup
func TestLookupHandlerValidAccount(t *testing.T) {
	token := "test-token"
	mu.Lock()
	sessions[token] = Session{Username: "dapo", ExpiresAt: time.Now().Add(time.Hour)}
	mu.Unlock()
	defer func() {
		mu.Lock()
		delete(sessions, token)
		mu.Unlock()
	}()

	req := httptest.NewRequest(http.MethodGet, "/lookup?account=0987654321", nil)
	req.AddCookie(&http.Cookie{Name: "session_token", Value: token})
	rr := httptest.NewRecorder()

	lookupHandler(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}
	if body := rr.Body.String(); body != "Jane Smith" {
		t.Fatalf("body = %q, want %q", body, "Jane Smith")
	}
}

// TestLookupHandlerInvalidAccountFormat tests lookup with invalid account format
func TestLookupHandlerInvalidAccountFormat(t *testing.T) {
	token := "test-token"
	mu.Lock()
	sessions[token] = Session{Username: "dapo", ExpiresAt: time.Now().Add(time.Hour)}
	mu.Unlock()
	defer func() {
		mu.Lock()
		delete(sessions, token)
		mu.Unlock()
	}()

	req := httptest.NewRequest(http.MethodGet, "/lookup?account=12345", nil)
	req.AddCookie(&http.Cookie{Name: "session_token", Value: token})
	rr := httptest.NewRecorder()

	lookupHandler(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

// TestLookupHandlerInvalidCharacters tests lookup with non-digit characters
func TestLookupHandlerInvalidCharacters(t *testing.T) {
	token := "test-token"
	mu.Lock()
	sessions[token] = Session{Username: "dapo", ExpiresAt: time.Now().Add(time.Hour)}
	mu.Unlock()
	defer func() {
		mu.Lock()
		delete(sessions, token)
		mu.Unlock()
	}()

	req := httptest.NewRequest(http.MethodGet, "/lookup?account=123456789a", nil)
	req.AddCookie(&http.Cookie{Name: "session_token", Value: token})
	rr := httptest.NewRecorder()

	lookupHandler(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

// TestLookupHandlerNotFound tests lookup for non-existent account
func TestLookupHandlerNotFound(t *testing.T) {
	token := "test-token"
	mu.Lock()
	sessions[token] = Session{Username: "dapo", ExpiresAt: time.Now().Add(time.Hour)}
	mu.Unlock()
	defer func() {
		mu.Lock()
		delete(sessions, token)
		mu.Unlock()
	}()

	req := httptest.NewRequest(http.MethodGet, "/lookup?account=9999999999", nil)
	req.AddCookie(&http.Cookie{Name: "session_token", Value: token})
	rr := httptest.NewRecorder()

	lookupHandler(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusNotFound)
	}
}

// TestDashboardHandlerUnauthorized tests dashboard access without session
func TestDashboardHandlerUnauthorized(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/dashboard", nil)
	rr := httptest.NewRecorder()

	dashboardHandler(rr, req)

	if rr.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusSeeOther)
	}
	if loc := rr.Header().Get("Location"); loc != "/" {
		t.Fatalf("redirect location = %q, want %q", loc, "/")
	}
}

// TestDashboardHandlerWithSession tests dashboard access with valid session
func TestDashboardHandlerWithSession(t *testing.T) {
	token := "test-token"
	mu.Lock()
	sessions[token] = Session{Username: "dapo", ExpiresAt: time.Now().Add(time.Hour)}
	mu.Unlock()
	defer func() {
		mu.Lock()
		delete(sessions, token)
		mu.Unlock()
	}()

	req := httptest.NewRequest(http.MethodGet, "/dashboard", nil)
	req.AddCookie(&http.Cookie{Name: "session_token", Value: token})
	rr := httptest.NewRecorder()

	dashboardHandler(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}
}

// TestLogoutHandler tests session destruction on logout
func TestLogoutHandler(t *testing.T) {
	token := "logout-test-token"
	mu.Lock()
	sessions[token] = Session{Username: "dapo", ExpiresAt: time.Now().Add(time.Hour)}
	mu.Unlock()

	req := httptest.NewRequest(http.MethodGet, "/logout", nil)
	req.AddCookie(&http.Cookie{Name: "session_token", Value: token})
	rr := httptest.NewRecorder()

	logoutHandler(rr, req)

	if rr.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusSeeOther)
	}

	// Verify session is deleted
	mu.RLock()
	_, ok := sessions[token]
	mu.RUnlock()
	if ok {
		t.Fatal("session should be deleted after logout")
	}
}

// TestLogoutHandlerNoSession tests logout without session
func TestLogoutHandlerNoSession(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/logout", nil)
	rr := httptest.NewRecorder()

	logoutHandler(rr, req)

	if rr.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusSeeOther)
	}
	if loc := rr.Header().Get("Location"); loc != "/" {
		t.Fatalf("redirect location = %q, want %q", loc, "/")
	}
}

// TestTransferHandlerUnauthorized tests transfer without authentication
func TestTransferHandlerUnauthorized(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/transfer", nil)
	rr := httptest.NewRecorder()

	transferHandler(rr, req)

	if rr.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusSeeOther)
	}
	if loc := rr.Header().Get("Location"); loc != "/" {
		t.Fatalf("redirect location = %q, want %q", loc, "/")
	}
}

// TestTransferHandlerInvalidMethod tests transfer with GET method
func TestTransferHandlerInvalidMethod(t *testing.T) {
	token := "test-token"
	mu.Lock()
	sessions[token] = Session{Username: "dapo", ExpiresAt: time.Now().Add(time.Hour)}
	mu.Unlock()
	defer func() {
		mu.Lock()
		delete(sessions, token)
		mu.Unlock()
	}()

	req := httptest.NewRequest(http.MethodGet, "/transfer", nil)
	req.AddCookie(&http.Cookie{Name: "session_token", Value: token})
	rr := httptest.NewRecorder()

	transferHandler(rr, req)

	if rr.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusSeeOther)
	}
	if loc := rr.Header().Get("Location"); loc != "/dashboard" {
		t.Fatalf("redirect location = %q, want %q", loc, "/dashboard")
	}
}

// TestTransferHandlerValidTransfer tests successful transfer
func TestTransferHandlerValidTransfer(t *testing.T) {
	token := "test-token"
	mu.Lock()
	sessions[token] = Session{Username: "dapo", ExpiresAt: time.Now().Add(time.Hour)}
	mu.Unlock()
	defer func() {
		mu.Lock()
		delete(sessions, token)
		mu.Unlock()
	}()

	body := strings.NewReader("amount=100&account_number=0987654321")
	req := httptest.NewRequest(http.MethodPost, "/transfer", body)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "session_token", Value: token})
	rr := httptest.NewRecorder()

	transferHandler(rr, req)

	if rr.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusSeeOther)
	}
	loc := rr.Header().Get("Location")
	if !strings.Contains(loc, "/dashboard") || !strings.Contains(loc, "success=1") {
		t.Fatalf("redirect location = %q, should contain /dashboard and success=1", loc)
	}
}
