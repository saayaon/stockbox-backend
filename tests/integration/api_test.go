//go:build integration

// Package integration holds end-to-end tests against a real, disposable PostgreSQL
// database. Every table in it is dropped. Run with:
//
//	STOCKBOX_TEST_DATABASE_URL=postgres://user:pass@localhost:5432/stockbox_test?sslmode=disable \
//	  make test-integration
package integration

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/saayaon/stockbox-backend/internal/config"
	"github.com/saayaon/stockbox-backend/internal/domain"
	"github.com/saayaon/stockbox-backend/internal/modules/user"
	"github.com/saayaon/stockbox-backend/internal/platform/database"
	"github.com/saayaon/stockbox-backend/internal/repository/postgres"
	"github.com/saayaon/stockbox-backend/internal/server"
	"github.com/saayaon/stockbox-backend/migrations"
)

func TestEndToEnd(t *testing.T) {
	raw := os.Getenv("STOCKBOX_TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("STOCKBOX_TEST_DATABASE_URL not set")
	}
	for _, mode := range []string{"cache_statement", "simple"} {
		t.Run(mode, func(t *testing.T) { runScenario(t, raw, mode) })
	}
}

func setup(t *testing.T, raw, mode string) (*server.Server, *httptest.Server) {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	port, _ := strconv.Atoi(u.Port())
	pw, _ := u.User.Password()
	cfgYAML := fmt.Sprintf("database:\n  host: %s\n  port: %d\n  name: %s\n  sslMode: disable\n  queryExecMode: %s\n",
		u.Hostname(), port, u.Path[1:], mode)
	env := map[string]string{
		config.EnvDatabaseUsername: u.User.Username(),
		config.EnvDatabasePassword: pw,
		config.EnvJWTSigningKey:    base64.StdEncoding.EncodeToString(ed25519.NewKeyFromSeed(make([]byte, 32)).Seed()),
	}
	cfg, err := config.Parse([]byte(cfgYAML), func(k string) (string, bool) { v, ok := env[k]; return v, ok })
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	db, err := postgres.Connect(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if _, err := db.Pool.Exec(ctx, `DROP SCHEMA public CASCADE`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(ctx, `CREATE SCHEMA public`); err != nil {
		t.Fatal(err)
	}
	var logOut io.Writer = io.Discard
	if os.Getenv("STOCKBOX_TEST_LOG") != "" {
		logOut = os.Stderr
	}
	log := slog.New(slog.NewTextHandler(logOut, nil))
	if err := database.Migrate(ctx, db, migrations.FS, log); err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(ctx, db, migrations.FS, log); err != nil { // a second run is a no-op
		t.Fatal(err)
	}
	a, err := server.New(cfg, log, db)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(a.Handler)
	t.Cleanup(srv.Close)
	return a, srv
}

type client struct {
	t     *testing.T
	base  string
	token string
}

type obj = map[string]any

func (c *client) call(method, path string, body any, want int) obj {
	c.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.base+path, rd)
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	if res.StatusCode != want {
		c.t.Fatalf("%s %s: status %d, want %d: %s", method, path, res.StatusCode, want, data)
	}
	out := obj{}
	if len(data) > 0 {
		_ = json.Unmarshal(data, &out)
	}
	return out
}

func errCode(o obj) string { return o["error"].(obj)["code"].(string) }

func (c *client) as(token string) *client { return &client{t: c.t, base: c.base, token: token} }

// signIn logs in with a temporary password, changes it and returns the access token
// and the full login response.
func signIn(c *client, phone, temp, newPw string) (string, obj) {
	c.t.Helper()
	res := c.call("POST", "/api/v1/auth/login", obj{"phone": phone, "password": temp, "device_id": "test"}, 200)
	if res["password_change_required"] != true {
		c.t.Fatalf("expected password change: %v", res)
	}
	pc := c.as(res["password_change_token"].(string))
	pc.call("GET", "/api/v1/items", nil, 403)
	res = pc.call("POST", "/api/v1/auth/password", obj{"current_password": temp, "new_password": newPw}, 200)
	return res["access_token"].(string), res
}

func id(o obj) int64 { return int64(o["id"].(float64)) }

func runScenario(t *testing.T, raw, mode string) {
	a, srv := setup(t, raw, mode)
	ctx := context.Background()
	anon := &client{t: t, base: srv.URL}
	ist, _ := time.LoadLocation("Asia/Kolkata")
	today := time.Now().In(ist)
	day := func(offset int) string { return today.AddDate(0, 0, offset).Format("2006-01-02") }

	// --- Bootstrap and sign-in -----------------------------------------------------
	boot, err := a.Users.Create(ctx, 0, user.CreateInput{Phone: "98765 43210", Name: "Owner", Role: domain.RoleAdmin})
	if err != nil {
		t.Fatal(err)
	}
	if e := anon.call("POST", "/api/v1/auth/login", obj{"phone": "9876543210", "password": "wrong-password"}, 401); errCode(e) != "INVALID_CREDENTIALS" {
		t.Fatal(e)
	}
	if e := anon.call("POST", "/api/v1/auth/login", obj{"phone": "9000000000", "password": "whatever1"}, 401); errCode(e) != "INVALID_CREDENTIALS" {
		t.Fatal("unknown phone must look like a wrong password")
	}
	res := anon.call("POST", "/api/v1/auth/login", obj{"phone": "+919876543210", "password": boot.TemporaryPassword}, 200)
	pc := anon.as(res["password_change_token"].(string))
	if e := pc.call("POST", "/api/v1/auth/password", obj{"current_password": boot.TemporaryPassword, "new_password": "password123"}, 400); errCode(e) != "WEAK_PASSWORD" {
		t.Fatal(e)
	}
	adminTok, adminLogin := signIn(anon, "9876543210", boot.TemporaryPassword, "owner-pass-2026")
	admin := anon.as(adminTok)
	if me := admin.call("GET", "/api/v1/me", nil, 200); me["role"] != "ADMIN" || me["must_change_password"] != false {
		t.Fatal(me)
	}
	anon.call("GET", "/api/v1/items", nil, 401)

	// --- Users ----------------------------------------------------------------------
	created := admin.call("POST", "/api/v1/admin/users", obj{"phone": "9123456780", "name": "Worker"}, 201)
	workerID := id(created["user"].(obj))
	workerTok, _ := signIn(anon, "9123456780", created["temporary_password"].(string), "worker-pass-1")
	worker := anon.as(workerTok)
	if e := worker.call("GET", "/api/v1/admin/users", nil, 403); errCode(e) != "FORBIDDEN" {
		t.Fatal(e)
	}
	admin.call("POST", "/api/v1/admin/users", obj{"phone": "+91 91234 56780", "name": "Dup"}, 409)

	// --- Catalogue and storage --------------------------------------------------------
	dye := admin.call("POST", "/api/v1/admin/items", obj{"name": "Dye", "unit": "kg"}, 201)
	admin.call("POST", "/api/v1/admin/items", obj{"name": " dye "}, 409)
	typeA := id(admin.call("POST", fmt.Sprintf("/api/v1/admin/items/%d/types", id(dye)), obj{"name": "A"}, 201))
	typeB := id(admin.call("POST", fmt.Sprintf("/api/v1/admin/items/%d/types", id(dye)), obj{"name": "B"}, 201))
	col := admin.call("POST", "/api/v1/admin/storage/columns", obj{"code": "a", "name": "Left wall", "rows": 3}, 201)
	boxes := col["boxes"].([]any)
	if col["code"] != "A" || len(boxes) != 3 || boxes[2].(obj)["code"] != "A-R3" {
		t.Fatal(col)
	}
	box1, box2 := id(boxes[0].(obj)), id(boxes[1].(obj))
	more := admin.call("POST", fmt.Sprintf("/api/v1/admin/storage/columns/%d/rows", id(col)), obj{"count": 2}, 201)
	if more["boxes"].([]any)[1].(obj)["code"] != "A-R5" {
		t.Fatal(more)
	}
	if items := worker.call("GET", "/api/v1/items", nil, 200)["items"].([]any); len(items) != 1 || len(items[0].(obj)["types"].([]any)) != 2 {
		t.Fatal(items)
	}

	// --- Entries --------------------------------------------------------------------
	entry := func(c *client, date string, typ, box int64, dir string, qty int, want int) obj {
		return c.call("POST", "/api/v1/entries", obj{"client_request_id": uuid.NewString(), "entry_date": date,
			"item_type_id": typ, "box_id": box, "direction": dir, "quantity": qty}, want)
	}
	cid := uuid.NewString()
	body := obj{"client_request_id": cid, "entry_date": day(0), "item_type_id": typeA, "box_id": box1, "direction": "IN", "quantity": 10}
	first := worker.call("POST", "/api/v1/entries", body, 201)
	replay := worker.call("POST", "/api/v1/entries", body, 200)
	if first["id"] != replay["id"] || first["box_code"] != "A-R1" || first["item_type_name"] != "A" {
		t.Fatalf("idempotency/view broken: %v %v", first, replay)
	}
	admin.call("POST", "/api/v1/entries", body, 409) // same client id, different user

	if e := entry(worker, day(0), typeA, box1, "OUT", 15, 409); errCode(e) != "INSUFFICIENT_STOCK" {
		t.Fatal(e)
	}
	// Taking stock out yesterday, before today's IN, would make yesterday negative.
	if e := entry(worker, day(-1), typeA, box1, "OUT", 4, 409); errCode(e) != "INSUFFICIENT_STOCK" {
		t.Fatal(e)
	}
	entry(worker, day(-2), typeA, box1, "IN", 1, 400)       // users may go back 1 day only
	entry(worker, day(1), typeA, box1, "IN", 1, 400)        // no future dates
	old := entry(admin, day(-5), typeA, box1, "IN", 3, 201) // admins may backdate
	entry(worker, day(-1), typeA, box1, "OUT", 2, 201)      // now fine: 3 in stock since day -5

	// Batch is all or nothing.
	batch := func(c *client, want int, es ...obj) obj {
		for _, e := range es {
			e["client_request_id"] = uuid.NewString()
			e["entry_date"] = day(0)
		}
		return c.call("POST", "/api/v1/entries/batch", obj{"entries": es}, want)
	}
	batch(worker, 409, obj{"item_type_id": typeB, "box_id": box2, "direction": "IN", "quantity": 5},
		obj{"item_type_id": typeB, "box_id": box2, "direction": "OUT", "quantity": 100})
	if cur := worker.call("GET", fmt.Sprintf("/api/v1/summary/current?item_type_id=%d", typeB), nil, 200); cur["total"].(float64) != 0 {
		t.Fatalf("failed batch left stock behind: %v", cur)
	}
	batch(worker, 201, obj{"item_type_id": typeB, "box_id": box2, "direction": "IN", "quantity": 7},
		obj{"item_type_id": typeB, "box_id": box2, "direction": "OUT", "quantity": 2})

	// Edit and delete rules.
	edited := worker.call("PATCH", "/api/v1/entries/"+first["id"].(string), obj{"quantity": 6}, 200)
	if edited["quantity"].(float64) != 6 || edited["updated_by"].(float64) != float64(workerID) {
		t.Fatal(edited)
	}
	worker.call("PATCH", "/api/v1/entries/"+old["id"].(string), obj{"quantity": 4}, 403)
	worker.call("DELETE", "/api/v1/entries/"+old["id"].(string), nil, 403)
	// Deleting the day -5 IN would make day -1 (OUT 2) negative.
	if e := admin.call("DELETE", "/api/v1/entries/"+old["id"].(string), nil, 409); errCode(e) != "INSUFFICIENT_STOCK" {
		t.Fatal(e)
	}
	// Type A in box 1: +3 (day -5) -2 (day -1) +6 (today) = 7.
	cur := worker.call("GET", "/api/v1/summary/current?group_by=type", nil, 200)
	if cur["total"].(float64) != 12 {
		t.Fatalf("current total = %v, want 12 (A=7, B=5)", cur)
	}
	daily := worker.call("GET", fmt.Sprintf("/api/v1/summary/daily?from=%s&to=%s&item_type_id=%d", day(-6), day(0), typeA), nil, 200)
	days := daily["days"].([]any)
	if len(days) != 7 || daily["opening"].(float64) != 0 || daily["closing"].(float64) != 7 ||
		days[1].(obj)["closing"].(float64) != 3 || days[5].(obj)["out"].(float64) != 2 {
		t.Fatalf("daily summary wrong: %v", daily)
	}
	onDay := worker.call("GET", "/api/v1/summary/day/"+day(-1)+"?group_by=box", nil, 200)
	if rows := onDay["rows"].([]any); len(rows) != 1 || rows[0].(obj)["quantity"].(float64) != 1 || rows[0].(obj)["box_code"] != "A-R1" {
		t.Fatalf("day summary wrong: %v", onDay)
	}
	st := worker.call("GET", "/api/v1/summary/storage", nil, 200)
	if c0 := st["columns"].([]any)[0].(obj); c0["total"].(float64) != 12 || len(c0["boxes"].([]any)) != 5 {
		t.Fatalf("storage summary wrong: %v", st)
	}

	// --- Concurrency: 20 parallel OUT 1 against 7 in stock --------------------------
	var wg sync.WaitGroup
	var mu sync.Mutex
	codes := map[int]int{}
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			b, _ := json.Marshal(obj{"client_request_id": uuid.NewString(), "entry_date": day(0), "item_type_id": typeA,
				"box_id": box1, "direction": "OUT", "quantity": 1})
			req, _ := http.NewRequest("POST", srv.URL+"/api/v1/entries", bytes.NewReader(b))
			req.Header.Set("Authorization", "Bearer "+workerTok)
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Error(err)
				return
			}
			res.Body.Close()
			mu.Lock()
			codes[res.StatusCode]++
			mu.Unlock()
		}()
	}
	wg.Wait()
	if codes[201] != 7 || codes[409] != 13 {
		t.Fatalf("concurrent OUTs: %v, want 7 created and 13 rejected", codes)
	}
	var bal int
	if err := a.DB.Pool.QueryRow(ctx, `SELECT quantity FROM stock_balances WHERE item_type_id=$1 AND box_id=$2`, typeA, box1).Scan(&bal); err != nil || bal != 0 {
		t.Fatalf("balance = %d, %v", bal, err)
	}

	// --- Deactivation rules ---------------------------------------------------------
	admin.call("PATCH", fmt.Sprintf("/api/v1/admin/storage/boxes/%d", box2), obj{"active": false}, 409)
	admin.call("PATCH", fmt.Sprintf("/api/v1/admin/items/%d", id(dye)), obj{"active": false}, 409)
	admin.call("PATCH", fmt.Sprintf("/api/v1/admin/items/%d?force=true", id(dye)), obj{"active": false}, 200)
	if e := entry(worker, day(0), typeB, box2, "OUT", 1, 409); errCode(e) != "INACTIVE_REFERENCE" {
		t.Fatal(e)
	}
	renamed := admin.call("PATCH", fmt.Sprintf("/api/v1/admin/storage/columns/%d", id(col)), obj{"code": "L"}, 200)
	if renamed["code"] != "L" {
		t.Fatal(renamed)
	}
	if st := admin.call("GET", "/api/v1/storage", nil, 200); st["columns"].([]any)[0].(obj)["boxes"].([]any)[0].(obj)["code"] != "L-R1" {
		t.Fatal("box codes not rewritten", st)
	}

	// --- Paging ---------------------------------------------------------------------
	p1 := worker.call("GET", "/api/v1/entries?limit=5", nil, 200)
	p2 := worker.call("GET", "/api/v1/entries?limit=5&cursor="+p1["next_cursor"].(string), nil, 200)
	if len(p1["items"].([]any)) != 5 || len(p2["items"].([]any)) != 5 || p1["items"].([]any)[4].(obj)["id"] == p2["items"].([]any)[0].(obj)["id"] {
		t.Fatal("paging broken")
	}
	if au := admin.call("GET", "/api/v1/admin/audit?entity=entry&limit=3", nil, 200); len(au["items"].([]any)) != 3 || au["next_cursor"] == nil {
		t.Fatal(au)
	}

	// --- Refresh rotation and reuse detection ----------------------------------------
	rt := adminLogin["refresh_token"].(string)
	rotated := anon.call("POST", "/api/v1/auth/refresh", obj{"refresh_token": rt}, 200)
	anon.call("POST", "/api/v1/auth/refresh", obj{"refresh_token": rt}, 401)                                // reuse
	anon.call("POST", "/api/v1/auth/refresh", obj{"refresh_token": rotated["refresh_token"].(string)}, 401) // family revoked
	admin = anon.as(rotated["access_token"].(string))

	// --- Admin safety and disabling --------------------------------------------------
	if e := admin.call("PATCH", fmt.Sprintf("/api/v1/admin/users/%d", boot.User.ID), obj{"role": "USER"}, 409); errCode(e) != "CONFLICT" {
		t.Fatal(e)
	}
	admin.call("PATCH", fmt.Sprintf("/api/v1/admin/users/%d", workerID), obj{"status": "DISABLED"}, 200)
	worker.call("GET", "/api/v1/me", nil, 401)
	anon.call("POST", "/api/v1/auth/login", obj{"phone": "9123456780", "password": "worker-pass-1"}, 401)

	// --- Lockout ---------------------------------------------------------------------
	third := admin.call("POST", "/api/v1/admin/users", obj{"phone": "9988776655", "name": "Third"}, 201)
	temp := third["temporary_password"].(string)
	for i := 0; i < 5; i++ {
		anon.call("POST", "/api/v1/auth/login", obj{"phone": "9988776655", "password": "nope-nope"}, 401)
	}
	if e := anon.call("POST", "/api/v1/auth/login", obj{"phone": "9988776655", "password": temp}, 423); errCode(e) != "ACCOUNT_LOCKED" {
		t.Fatal(e)
	}
	reset := admin.call("POST", fmt.Sprintf("/api/v1/admin/users/%d/reset-password", id(third["user"].(obj))), nil, 200)
	signIn(anon, "9988776655", reset["temporary_password"].(string), "third-pass-99")

	// Sanity: the schema rejects negative balances even if a bug slipped past the service.
	_, err = a.DB.Pool.Exec(ctx, `UPDATE stock_balances SET quantity = -1 WHERE item_type_id = $1`, typeB)
	if !database.IsCheckViolation(err) {
		t.Fatalf("expected check violation, got %v", err)
	}
}
