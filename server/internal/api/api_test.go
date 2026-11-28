package api_test

// Tests d'intégration : nécessitent une base PostgreSQL JETABLE.
//   TEST_DATABASE_URL=postgres://postgres@localhost:5432/textile_test?sslmode=disable go test ./...
// ATTENTION : le schéma public de cette base est effacé au début des tests.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/belloumi79/Mini-ERP-textile/server/internal/api"
	"github.com/belloumi79/Mini-ERP-textile/server/internal/auth"
	"github.com/belloumi79/Mini-ERP-textile/server/internal/db"
	"github.com/belloumi79/Mini-ERP-textile/server/migrations"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type env struct {
	t    *testing.T
	h    http.Handler
	pool *pgxpool.Pool
}

func setup(t *testing.T) *env {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL non défini")
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatal(err)
	}
	// une seconde passe ne doit rien appliquer
	again, err := db.Migrate(ctx, pool, migrations.FS)
	if err != nil || len(again) != 0 {
		t.Fatalf("migration non idempotente: %v %v", again, err)
	}
	if _, err := api.EnsureAdmin(ctx, pool, "admin", "Admin#2026!"); err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	s := api.New(pool, auth.Issuer{Secret: []byte("test-secret-test-secret-test-secret!!"), TTL: time.Minute}, time.Hour, "*")
	return &env{t: t, h: s.Router(), pool: pool}
}

func (e *env) do(method, path, token string, body any) (int, map[string]any) {
	e.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, "/api/v1"+path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, req)
	out := map[string]any{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func (e *env) must(want int, method, path, token string, body any) map[string]any {
	e.t.Helper()
	code, out := e.do(method, path, token, body)
	if code != want {
		e.t.Fatalf("%s %s: attendu %d, reçu %d: %v", method, path, want, code, out)
	}
	return out
}

func id(m map[string]any) int64 { return int64(m["id"].(float64)) }

func (e *env) login(user, pw string) (string, string) {
	out := e.must(200, "POST", "/auth/login", "", map[string]string{"username": user, "password": pw})
	return out["access_token"].(string), out["refresh_token"].(string)
}

func TestPhase1(t *testing.T) {
	e := setup(t)

	// --- authentification ---
	e.must(401, "POST", "/auth/login", "", map[string]string{"username": "admin", "password": "mauvais"})
	e.must(401, "GET", "/colors", "", nil)
	admin, refresh := e.login("admin", "Admin#2026!")
	me := e.must(200, "GET", "/auth/me", admin, nil)
	if me["role"] != "ADMIN" {
		t.Fatalf("rôle inattendu: %v", me)
	}

	// rotation du jeton de rafraîchissement + détection de réutilisation
	r2 := e.must(200, "POST", "/auth/refresh", "", map[string]string{"refresh_token": refresh})
	e.must(401, "POST", "/auth/refresh", "", map[string]string{"refresh_token": refresh}) // réutilisation
	e.must(401, "POST", "/auth/refresh", "", map[string]string{"refresh_token": r2["refresh_token"].(string)}) // famille révoquée

	// --- utilisateurs & RBAC ---
	e.must(201, "POST", "/users", admin, map[string]string{"username": "magasin1", "full_name": "Sami Magasin",
		"role": "MAGASINIER", "password": "Magasin#2026"})
	e.must(201, "POST", "/users", admin, map[string]string{"username": "coupe1", "full_name": "Chef Coupe",
		"role": "CHEF_PRODUCTION", "password": "Coupe#2026!"})
	e.must(400, "POST", "/users", admin, map[string]string{"username": "x1x", "full_name": "X", "role": "PDG", "password": "12345678"})
	mag, _ := e.login("magasin1", "Magasin#2026")
	coupe, _ := e.login("coupe1", "Coupe#2026!")
	e.must(403, "GET", "/users", mag, nil)
	e.must(403, "GET", "/audit", mag, nil)

	// --- référentiels ---
	grid := e.must(201, "POST", "/size-grids", coupe, map[string]any{"code": "ALPHA", "label": "XS à XXL"})
	for i, sz := range []string{"S", "M", "L", "XL"} {
		e.must(201, "POST", "/size-grid-items", coupe, map[string]any{"grid_id": id(grid), "size_code": sz, "position": i})
	}
	e.must(409, "POST", "/size-grid-items", coupe, map[string]any{"grid_id": id(grid), "size_code": "M"})
	navy := e.must(201, "POST", "/colors", coupe, map[string]any{"code": "NAV", "label": "Marine", "pantone": "19-4024"})
	white := e.must(201, "POST", "/colors", coupe, map[string]any{"code": "WHT", "label": "Blanc"})
	e.must(409, "POST", "/colors", coupe, map[string]any{"code": "NAV", "label": "Doublon"})

	cust := e.must(201, "POST", "/customers", admin, map[string]any{"code": "C-FR01", "name": "Maison Lyon SAS", "country": "FR"})
	e.must(403, "POST", "/customers", mag, map[string]any{"code": "C-X", "name": "X"})
	sup := e.must(201, "POST", "/suppliers", mag, map[string]any{"code": "F-IT01", "name": "Tessitura Como", "kind": "ETRANGER", "country": "IT"})
	e.must(400, "POST", "/suppliers", mag, map[string]any{"code": "F-BAD", "name": "Bad", "kind": "AUTRE"})

	fabric := e.must(201, "POST", "/materials", mag, map[string]any{"code": "TIS-POP-150", "label": "Popeline coton 150",
		"category": "TISSU", "unit": "M", "width_cm": 150, "weight_gsm": 120, "default_supplier_id": id(sup), "roll_tracked": true})
	button := e.must(201, "POST", "/materials", mag, map[string]any{"code": "BTN-18L", "label": "Bouton 18L", "category": "BOUTON", "unit": "PCE"})

	// articles : le magasinier ne crée pas d'article
	e.must(403, "POST", "/articles", mag, map[string]any{"code": "CH-01", "label": "Chemise", "size_grid_id": id(grid)})
	e.must(400, "POST", "/articles", coupe, map[string]any{"code": "CH-01", "label": "Chemise"}) // grille manquante
	art := e.must(201, "POST", "/articles", coupe, map[string]any{"code": "CH-01", "customer_ref": "ML-SS27-114",
		"label": "Chemise homme ML", "customer_id": id(cust), "size_grid_id": id(grid)})
	e.must(201, "POST", "/article-colors", coupe, map[string]any{"article_id": id(art), "color_id": id(navy)})
	e.must(201, "POST", "/article-colors", coupe, map[string]any{"article_id": id(art), "color_id": id(white)})

	gen := e.must(200, "POST", fmt.Sprintf("/articles/%d/variants/generate", id(art)), coupe, nil)
	if gen["created"].(float64) != 8 {
		t.Fatalf("8 variantes attendues, reçu %v", gen["created"])
	}
	gen = e.must(200, "POST", fmt.Sprintf("/articles/%d/variants/generate", id(art)), coupe, nil)
	if gen["created"].(float64) != 0 {
		t.Fatalf("génération non idempotente: %v", gen)
	}
	mx := e.must(200, "GET", fmt.Sprintf("/articles/%d/matrix", id(art)), mag, nil)
	if len(mx["variants"].([]any)) != 8 || len(mx["sizes"].([]any)) != 4 {
		t.Fatalf("matrice incorrecte: %v", mx)
	}
	list := e.must(200, "GET", fmt.Sprintf("/article-variants?article_id=%d&q=NAV", id(art)), mag, nil)
	if list["total"].(float64) != 4 {
		t.Fatalf("filtre variantes: %v", list["total"])
	}

	// une taille d'une autre grille est refusée
	other := e.must(201, "POST", "/size-grids", coupe, map[string]any{"code": "NUM", "label": "36-46"})
	s38 := e.must(201, "POST", "/size-grid-items", coupe, map[string]any{"grid_id": id(other), "size_code": "38"})
	e.must(400, "POST", "/article-variants", coupe, map[string]any{"article_id": id(art), "color_id": id(navy),
		"size_item_id": id(s38), "sku": "CH-01-NAV-38"})

	// nomenclature
	e.must(201, "POST", "/bom-lines", coupe, map[string]any{"article_id": id(art), "material_id": id(fabric),
		"consumption": 1.65, "waste_rate": 4.5, "placement": "corps"})
	e.must(201, "POST", "/bom-lines", coupe, map[string]any{"article_id": id(art), "material_id": id(button), "consumption": 9})
	e.must(409, "POST", "/bom-lines", coupe, map[string]any{"article_id": id(art), "material_id": id(button), "consumption": 10})
	e.must(400, "POST", "/bom-lines", coupe, map[string]any{"article_id": id(art), "material_id": id(fabric), "consumption": 0, "placement": "col"})
	bom := e.must(200, "GET", fmt.Sprintf("/bom-lines?article_id=%d", id(art)), mag, nil)
	if bom["total"].(float64) != 2 {
		t.Fatalf("BOM: %v", bom)
	}

	// mise à jour partielle + chaîne vide => NULL
	upd := e.must(200, "PATCH", fmt.Sprintf("/materials/%d", id(fabric)), mag, map[string]any{"width_cm": 148, "composition": ""})
	if upd["width_cm"].(float64) != 148 || upd["composition"] != nil {
		t.Fatalf("PATCH: %v", upd)
	}
	e.must(200, "PATCH", fmt.Sprintf("/colors/%d", id(white)), coupe, map[string]any{"label": "Blanc optique"})

	// suppression protégée par les clés étrangères
	e.must(409, "DELETE", fmt.Sprintf("/colors/%d", id(navy)), coupe, nil)
	e.must(404, "GET", "/colors/999999", mag, nil)

	// --- journal d'audit ---
	aud := e.must(200, "GET", fmt.Sprintf("/audit?table=materials&record_id=%d", id(fabric)), admin, nil)
	items := aud["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("2 entrées d'audit attendues, reçu %d", len(items))
	}
	last := items[0].(map[string]any)
	if last["action"] != "UPDATE" || last["username"] != "magasin1" {
		t.Fatalf("audit: %v", last)
	}
	users := e.must(200, "GET", "/audit?table=users", admin, nil)
	for _, it := range users["items"].([]any) {
		raw, _ := json.Marshal(it)
		if bytes.Contains(raw, []byte("password_hash")) {
			t.Fatal("le hash du mot de passe ne doit pas apparaître dans l'audit")
		}
	}
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_log`).Scan(&n); err != nil || n == 0 {
		t.Fatalf("audit vide: %v", err)
	}
	if _, err := e.pool.Exec(context.Background(), `DELETE FROM audit_log`); err == nil {
		t.Fatal("audit_log doit être en lecture seule")
	}

	// --- douane (Phase 2, CRUD simple) ---
	e.must(403, "POST", "/customs-files", coupe, map[string]any{"file_number": "AT-1", "regime": "AT"})
	cf := e.must(201, "POST", "/customs-files", admin, map[string]any{"file_number": "AT-2026-0001", "dum_number": "DUM-778899",
		"regime": "AT", "supplier_id": id(sup), "declaration_date": "2026-11-20", "clearance_deadline": "2027-11-20"})
	e.must(201, "POST", "/customs-file-lines", admin, map[string]any{"customs_file_id": id(cf), "material_id": id(fabric),
		"quantity": 5000, "unit": "M", "value": 21500.50, "currency": "EUR"})
	e.must(400, "POST", "/customs-files", admin, map[string]any{"file_number": "AT-3", "regime": "AT", "declaration_date": "20/11/2026"})

	// changement de mot de passe : révoque les sessions
	e.must(204, "POST", "/auth/change-password", mag, map[string]string{"current_password": "Magasin#2026", "new_password": "Nouveau#2027"})
	e.login("magasin1", "Nouveau#2027")

	// désactivation
	magID := int64(0)
	ul := e.must(200, "GET", "/users", admin, nil)
	for _, u := range ul["items"].([]any) {
		if u.(map[string]any)["username"] == "magasin1" {
			magID = int64(u.(map[string]any)["id"].(float64))
		}
	}
	e.must(200, "PATCH", fmt.Sprintf("/users/%d", magID), admin, map[string]any{"active": false})
	e.must(401, "POST", "/auth/login", "", map[string]string{"username": "magasin1", "password": "Nouveau#2027"})
	e.must(400, "PATCH", fmt.Sprintf("/users/%d", id(me)), admin, map[string]any{"active": false})
}

func TestLoginLockout(t *testing.T) {
	e := setup(t)
	for i := 0; i < 5; i++ {
		e.must(401, "POST", "/auth/login", "", map[string]string{"username": "admin", "password": "faux"})
	}
	e.must(429, "POST", "/auth/login", "", map[string]string{"username": "admin", "password": "Admin#2026!"})
}
