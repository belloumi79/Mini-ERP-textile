// textile-erp-tools : outils de recette.
//
//	textile-erp-tools seed  -url http://localhost:8080 -user admin -password ...   (données de démonstration / formation)
//	textile-erp-tools bench -url http://serveur:8080 -user admin -password ... -clients 20 -duration 30s
//
// Les deux passent par l'API (mêmes règles métier, même journal d'audit que les écrans).
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

type client struct {
	base, token string
	http        *http.Client
}

func (c *client) do(method, path string, body any) (int, map[string]any, time.Duration, error) {
	var buf io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		buf = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.base+"/api/v1"+path, buf)
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	t0 := time.Now()
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, 0, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	d := time.Since(t0)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out, d, nil
}

func (c *client) must(method, path string, body any) map[string]any {
	code, out, _, err := c.do(method, path, body)
	if err != nil {
		die("%s %s : %v", method, path, err)
	}
	if code >= 300 {
		die("%s %s : HTTP %d %v", method, path, code, out)
	}
	return out
}

func die(f string, a ...any) {
	fmt.Fprintf(os.Stderr, "ERREUR : "+f+"\n", a...)
	os.Exit(1)
}

func round2(x float64) float64 { return float64(int64(x*100+0.5)) / 100 }

func id(m map[string]any) int64 { return int64(m["id"].(float64)) }

func login(base, user, pw string) *client {
	c := &client{base: strings.TrimRight(base, "/"), http: &http.Client{Timeout: 60 * time.Second}}
	out := c.must("POST", "/auth/login", map[string]string{"username": user, "password": pw})
	c.token = out["access_token"].(string)
	return c
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("usage : textile-erp-tools seed|bench [options]")
		os.Exit(2)
	}
	fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	url := fs.String("url", "http://localhost:8080", "adresse de l'API")
	user := fs.String("user", "admin", "compte administrateur")
	pw := fs.String("password", os.Getenv("ERP_ADMIN_PASSWORD"), "mot de passe (ou ERP_ADMIN_PASSWORD)")
	articles := fs.Int("articles", 20, "seed : nombre d'articles")
	extraRolls := fs.Int("rolls", 300, "seed : rouleaux supplémentaires en stock")
	cut := fs.Int("cut", 8, "seed : articles coupés et passés en atelier")
	clients := fs.Int("clients", 20, "bench : postes simultanés")
	duration := fs.Duration("duration", 30*time.Second, "bench : durée")
	_ = fs.Parse(os.Args[2:])
	c := login(*url, *user, *pw)
	switch os.Args[1] {
	case "seed":
		seed(c, *articles, *extraRolls, *cut)
	case "bench":
		bench(*url, *user, *pw, *clients, *duration)
	default:
		die("commande inconnue %q", os.Args[1])
	}
}

// ---------------------------------------------------------------------
// Données de démonstration
// ---------------------------------------------------------------------

func seed(c *client, nArticles, extraRolls, nCut int) {
	if code, out, _, _ := c.do("GET", "/customer-orders?q=DEMO", nil); code == 200 && out["total"].(float64) > 0 {
		die("des données de démonstration existent déjà (commandes DEMO-*)")
	}
	r := rand.New(rand.NewSource(72))
	t0 := time.Now()
	const demoPw = "Demo#2026!"
	for _, u := range [][3]string{{"direction1", "Direction démo", "DIRECTION"}, {"magasin1", "Magasinier démo", "MAGASINIER"},
		{"coupe1", "Chef de production démo", "CHEF_PRODUCTION"}, {"transit1", "Transit démo", "TRANSIT"}} {
		if code, _, _, _ := c.do("POST", "/users", map[string]any{"username": u[0], "full_name": u[1], "role": u[2], "password": demoPw}); code >= 300 && code != 409 {
			fmt.Printf("  utilisateur %s : HTTP %d (ignoré)\n", u[0], code)
		}
	}
	wh := map[string]int64{}
	for _, w := range [][3]string{{"MAG", "Magasin matières", "MAGASIN"}, {"CPE", "Salle de coupe", "COUPE"},
		{"ATL", "Atelier", "ATELIER"}, {"EXP", "Quai d'expédition", "EXPEDITION"}, {"CHU", "Chutes", "CHUTES"}} {
		wh[w[0]] = id(c.must("POST", "/warehouses", map[string]any{"code": w[0] + "-D", "label": w[1], "kind": w[2]}))
	}
	var stations []int64
	for _, w := range [][3]string{{"CH1", "Chaîne 1", "CHAINE"}, {"CH2", "Chaîne 2", "CHAINE"}, {"CH3", "Chaîne 3", "CHAINE"},
		{"FIN", "Finition", "FINITION"}, {"CQ", "Contrôle qualité", "CONTROLE_QUALITE"}, {"EMB", "Emballage", "EMBALLAGE"}} {
		stations = append(stations, id(c.must("POST", "/workstations", map[string]any{"code": w[0] + "-D", "label": w[1], "kind": w[2]})))
	}
	grid := id(c.must("POST", "/size-grids", map[string]any{"code": "ADULTE-D", "label": "S à XXL"}))
	var sizes []int64
	for i, s := range []string{"S", "M", "L", "XL", "XXL"} {
		sizes = append(sizes, id(c.must("POST", "/size-grid-items", map[string]any{"grid_id": grid, "size_code": s, "position": i})))
	}
	var colors []int64
	for _, col := range [][2]string{{"NAV", "Marine"}, {"BLC", "Blanc"}, {"NR", "Noir"}, {"GRS", "Gris chiné"}, {"RGE", "Rouge"}, {"VRT", "Vert"}} {
		colors = append(colors, id(c.must("POST", "/colors", map[string]any{"code": col[0] + "D", "label": col[1]})))
	}
	var customers []int64
	for i, cu := range [][2]string{{"Mode Lyon SA", "FR"}, {"Textil Handel GmbH", "DE"}, {"Moda Roma Srl", "IT"}} {
		customers = append(customers, id(c.must("POST", "/customers", map[string]any{"code": fmt.Sprintf("CLD%d", i+1), "name": cu[0], "country": cu[1]})))
	}
	sup := id(c.must("POST", "/suppliers", map[string]any{"code": "FRD1", "name": "Tissages Européens", "kind": "ETRANGER", "country": "IT"}))
	var fabrics []int64
	for i, f := range []string{"Piqué coton 220 g", "Jersey 180 g", "Molleton 280 g", "Popeline 120 g"} {
		fabrics = append(fabrics, id(c.must("POST", "/materials", map[string]any{"code": fmt.Sprintf("TISD%d", i+1), "label": f,
			"category": "TISSU", "unit": "M", "width_cm": 160, "roll_tracked": true})))
	}
	btn := id(c.must("POST", "/materials", map[string]any{"code": "BTND", "label": "Bouton 4 trous", "category": "BOUTON", "unit": "PCE"}))
	lbl := id(c.must("POST", "/materials", map[string]any{"code": "ETQD", "label": "Étiquette tissée", "category": "ETIQUETTE", "unit": "PCE"}))
	thr := id(c.must("POST", "/materials", map[string]any{"code": "FILD", "label": "Fil polyester 5000 m", "category": "FIL", "unit": "CONE"}))

	type art struct {
		id, fabric, customer int64
		colors               []int64
		cons                 float64
	}
	var arts []art
	for i := 0; i < nArticles; i++ {
		a := art{fabric: fabrics[i%len(fabrics)], customer: customers[i%len(customers)], cons: 1.1 + float64(r.Intn(6))/10}
		a.id = id(c.must("POST", "/articles", map[string]any{"code": fmt.Sprintf("ART-D%03d", i+1), "label": fmt.Sprintf("Modèle démo %d", i+1),
			"size_grid_id": grid, "customer_id": a.customer, "customer_ref": fmt.Sprintf("REF-%04d", 1000+i)}))
		for k := 0; k < 2+r.Intn(2); k++ {
			col := colors[(i+k)%len(colors)]
			a.colors = append(a.colors, col)
			c.must("POST", "/article-colors", map[string]any{"article_id": a.id, "color_id": col})
		}
		c.must("POST", fmt.Sprintf("/articles/%d/variants/generate", a.id), nil)
		c.must("POST", "/bom-lines", map[string]any{"article_id": a.id, "material_id": a.fabric, "consumption": a.cons, "waste_rate": 4, "placement": "corps"})
		c.must("POST", "/bom-lines", map[string]any{"article_id": a.id, "material_id": btn, "consumption": 3})
		c.must("POST", "/bom-lines", map[string]any{"article_id": a.id, "material_id": lbl, "consumption": 2})
		c.must("POST", "/bom-lines", map[string]any{"article_id": a.id, "material_id": thr, "consumption": 0.02})
		arts = append(arts, a)
	}
	fmt.Printf("Référentiels : %d articles, %d tailles, %d coloris (%s)\n", nArticles, len(sizes), len(colors), time.Since(t0).Round(time.Second))

	// Commandes
	type order struct {
		id    int64
		art   art
		color int64
		qty   int
	}
	var orders []order
	for i, a := range arts {
		o := id(c.must("POST", "/customer-orders", map[string]any{"number": fmt.Sprintf("DEMO-%03d", i+1), "customer_id": a.customer,
			"customer_po": fmt.Sprintf("PO-%05d", 20000+i), "ship_date": time.Now().AddDate(0, 0, 30+i).Format("2006-01-02")}))
		var cells []map[string]any
		total := 0
		for _, col := range a.colors {
			for k, s := range sizes {
				q := []int{40, 80, 80, 50, 20}[k] + r.Intn(3)*10
				total += q
				cells = append(cells, map[string]any{"color_id": col, "size_item_id": s, "quantity": q, "unit_price": 5.5 + float64(r.Intn(30))/10})
			}
		}
		c.must("PUT", fmt.Sprintf("/customer-orders/%d/matrix", o), map[string]any{"article_id": a.id, "cells": cells})
		c.must("POST", fmt.Sprintf("/customer-orders/%d/confirm", o), nil)
		orders = append(orders, order{id: o, art: a, color: a.colors[0], qty: total})
	}

	// Dossier AT + réception des tissus
	need := map[[2]int64]float64{} // (tissu, coloris) -> mètres pour les coupes de démo
	for i := 0; i < nCut && i < len(orders); i++ {
		o := orders[i]
		need[[2]int64{o.art.fabric, o.color}] += float64(o.qty) / float64(len(o.art.colors)) * o.art.cons * 1.15
	}
	at := id(c.must("POST", "/customs-files", map[string]any{"file_number": "AT-DEMO-1", "dum_number": "DUM-2026-0072", "regime": "AT",
		"supplier_id": sup, "declaration_date": time.Now().AddDate(0, -1, 0).Format("2006-01-02"), "customs_office": "Radès",
		"clearance_deadline": time.Now().AddDate(1, 0, 0).Format("2006-01-02")}))
	type rollSpec struct {
		fabric, color int64
		length        float64
	}
	var rolls []rollSpec
	for k, m := range need {
		for left := m; left > 0; left -= 100 {
			rolls = append(rolls, rollSpec{k[0], k[1], 95 + float64(r.Intn(11))})
		}
	}
	for i := 0; i < extraRolls; i++ {
		a := arts[r.Intn(len(arts))]
		rolls = append(rolls, rollSpec{a.fabric, a.colors[r.Intn(len(a.colors))], 90 + float64(r.Intn(21))})
	}
	perMat := map[int64]float64{}
	for _, rs := range rolls {
		perMat[rs.fabric] += rs.length
	}
	for _, f := range fabrics {
		if perMat[f] > 0 {
			c.must("POST", "/customs-file-lines", map[string]any{"customs_file_id": at, "material_id": f, "quantity": perMat[f] * 1.02, "unit": "M"})
		}
	}
	for _, m := range [][2]any{{btn, 200000.0}, {lbl, 150000.0}, {thr, 2000.0}} {
		c.must("POST", "/customs-file-lines", map[string]any{"customs_file_id": at, "material_id": m[0], "quantity": m[1], "unit": map[int64]string{btn: "PCE", lbl: "PCE", thr: "CONE"}[m[0].(int64)]})
	}
	rec := id(c.must("POST", "/receipts", map[string]any{"number": "BE-DEMO-1", "supplier_id": sup, "customs_file_id": at, "warehouse_id": wh["MAG"]}))
	lines := map[[2]int64]int64{}
	perLine := map[[2]int64]float64{}
	for _, rs := range rolls {
		perLine[[2]int64{rs.fabric, rs.color}] += rs.length
	}
	for i, rs := range rolls {
		k := [2]int64{rs.fabric, rs.color}
		if _, ok := lines[k]; !ok {
			lines[k] = id(c.must("POST", "/receipt-lines", map[string]any{"receipt_id": rec, "material_id": rs.fabric, "color_id": rs.color,
				"quantity_declared": perLine[k], "quantity_received": 0}))
		}
		c.must("POST", "/fabric-rolls", map[string]any{"roll_number": fmt.Sprintf("RD%05d", i+1), "material_id": rs.fabric, "color_id": rs.color,
			"dye_lot": fmt.Sprintf("B%02d", 1+r.Intn(4)), "width_cm": 160, "length_declared_m": rs.length,
			"length_measured_m": rs.length - float64(r.Intn(3))/2, "receipt_line_id": lines[k]})
	}
	for _, m := range [][2]any{{btn, 200000}, {lbl, 150000}, {thr, 2000}} {
		c.must("POST", "/receipt-lines", map[string]any{"receipt_id": rec, "material_id": m[0], "quantity_declared": m[1], "quantity_received": m[1]})
	}
	c.must("POST", fmt.Sprintf("/receipts/%d/validate", rec), nil)
	fmt.Printf("Stock : %d rouleaux réceptionnés sous AT-DEMO-1 (%s)\n", len(rolls), time.Since(t0).Round(time.Second))

	// Coupe + atelier
	bundles := 0
	for i := 0; i < nCut && i < len(orders); i++ {
		o := orders[i]
		const plies = 40
		co := id(c.must("POST", "/cutting-orders", map[string]any{"number": fmt.Sprintf("OC-D%03d", i+1), "order_id": o.id,
			"article_id": o.art.id, "color_id": o.color, "material_id": o.art.fabric, "plies": plies, "ply_allowance_m": 0.04,
			"planned_date": time.Now().Format("2006-01-02")}))
		c.must("POST", fmt.Sprintf("/cutting-orders/%d/fill-from-order", co), nil)
		sz := c.must("GET", fmt.Sprintf("/cutting-order-sizes?cutting_order_id=%d", co), nil)["items"].([]any)
		ratio := 0
		for _, s := range sz {
			ratio += int(s.(map[string]any)["ratio"].(float64))
		}
		marker := float64(ratio) * o.art.cons * 0.97
		c.must("PATCH", fmt.Sprintf("/cutting-orders/%d", co), map[string]any{"marker_length_m": round2(marker)})
		needM := (marker + 0.04) * plies
		avail := c.must("GET", fmt.Sprintf("/fabric-rolls?material_id=%d&color_id=%d&status=EN_STOCK&limit=500", o.art.fabric, o.color), nil)["items"].([]any)
		var ids []int64
		var rems []float64
		got := 0.0
		for _, x := range avail {
			m := x.(map[string]any)
			if got >= needM {
				break
			}
			var rem float64
			fmt.Sscan(fmt.Sprint(m["remaining_m"]), &rem)
			if rem < 5 { // fin de rouleau : laissée au magasin
				continue
			}
			ids = append(ids, id(m))
			rems = append(rems, rem)
			got += rem
		}
		if got < needM {
			fmt.Printf("  OC-D%03d : tissu insuffisant (%.0f m pour %.0f m), ignoré\n", i+1, got, needM)
			continue
		}
		c.must("POST", fmt.Sprintf("/cutting-orders/%d/start", co), map[string]any{"coupe_warehouse_id": wh["CPE"], "roll_ids": ids})
		var rr []map[string]any
		left := got - needM*1.01
		for k, rid := range ids {
			e := map[string]any{"roll_id": rid, "end_bit_m": 0.3}
			if back := left - 0.3*float64(len(ids)); k == len(ids)-1 && back > 1 && back < rems[k]-0.3 {
				e["returned_m"] = round2(back)
			}
			rr = append(rr, e)
		}
		c.must("POST", fmt.Sprintf("/cutting-orders/%d/complete", co), map[string]any{"rolls": rr, "return_warehouse_id": wh["MAG"],
			"chutes_warehouse_id": wh["CHU"], "bundle_size": 25})
		bl := c.must("GET", fmt.Sprintf("/cutting-orders/%d/bundles", co), nil)["items"].([]any)
		for _, b := range bl {
			code := b.(map[string]any)["bundle_code"].(string)
			line := stations[r.Intn(3)]
			for _, st := range []struct {
				stage string
				ws    int64
			}{{"ENTREE_CHAINE", line}, {"SORTIE_CHAINE", line}, {"SORTIE_FINITION", stations[3]}} {
				c.must("POST", "/production/events", map[string]any{"bundle_code": code, "stage": st.stage, "workstation_id": st.ws})
			}
			if r.Intn(5) == 0 {
				c.must("POST", "/production/events", map[string]any{"bundle_code": code, "stage": "REBUT", "quantity": 1, "workstation_id": stations[4], "notes": "tache"})
			}
			c.must("POST", "/production/events", map[string]any{"bundle_code": code, "stage": "CONTROLE_OK", "workstation_id": stations[4]})
			bundles++
		}
	}
	fmt.Printf("Coupe et atelier : %d paquets suivis (%s)\n", bundles, time.Since(t0).Round(time.Second))

	// Expéditions : les 2 premières commandes coupées, quantités contrôlées OK
	for i := 0; i < 2 && i < nCut; i++ {
		o := orders[i]
		sh := id(c.must("POST", "/shipments", map[string]any{"number": fmt.Sprintf("EXP-D%03d", i+1), "customer_id": o.art.customer,
			"transport_mode": "MER", "invoice_number": fmt.Sprintf("FA-D%03d", i+1)}))
		prog := c.must("GET", fmt.Sprintf("/customer-orders/%d/progress", o.id), nil)["items"].([]any)
		packed := 0
		for _, p := range prog {
			m := p.(map[string]any)
			q := int(m["ok_qty"].(float64) - m["shipped_qty"].(float64))
			if q <= 0 {
				continue
			}
			c.must("POST", fmt.Sprintf("/shipments/%d/pack", sh), map[string]any{"order_line_id": int64(m["order_line_id"].(float64)),
				"quantity": q, "per_carton": 30, "gross_kg": 9.5, "net_kg": 8.2, "dimensions_cm": "60x40x40"})
			packed += q
		}
		if packed == 0 {
			continue
		}
		c.must("POST", fmt.Sprintf("/shipments/%d/ready", sh), nil)
		c.must("PATCH", fmt.Sprintf("/shipments/%d", sh), map[string]any{"export_declaration": fmt.Sprintf("EX-2026-D%03d", i+1)})
		c.must("POST", fmt.Sprintf("/shipments/%d/ship", sh), nil)
	}
	fmt.Printf("Terminé en %s. Comptes de démonstration : direction1, magasin1, coupe1, transit1 (mot de passe %s)\n",
		time.Since(t0).Round(time.Second), demoPw)
}

// ---------------------------------------------------------------------
// Mesure de latence
// ---------------------------------------------------------------------

type sample struct {
	name string
	d    time.Duration
	code int
}

func bench(base, user, pw string, n int, dur time.Duration) {
	c := login(base, user, pw)
	pick := func(path string) []int64 {
		out := c.must("GET", path, nil)
		var ids []int64
		for _, x := range out["items"].([]any) {
			ids = append(ids, id(x.(map[string]any)))
		}
		return ids
	}
	orders := pick("/customer-orders?limit=200")
	cos := pick("/cutting-orders?limit=200")
	if len(orders) == 0 || len(cos) == 0 {
		die("base vide : lancez d'abord « seed »")
	}
	reads := []func(r *rand.Rand) (string, string){
		func(r *rand.Rand) (string, string) { return "stock", "/stock" },
		func(r *rand.Rand) (string, string) { return "stock/lots", "/stock/lots" },
		func(r *rand.Rand) (string, string) { return "rouleaux (recherche)", "/fabric-rolls?q=RD0&limit=50" },
		func(r *rand.Rand) (string, string) { return "apurement", "/customs/clearance" },
		func(r *rand.Rand) (string, string) { return "en-cours atelier", "/production/wip?open=true" },
		func(r *rand.Rand) (string, string) { return "production du jour", "/production/daily" },
		func(r *rand.Rand) (string, string) {
			return "grille commande", fmt.Sprintf("/customer-orders/%d/matrix", orders[r.Intn(len(orders))])
		},
		func(r *rand.Rand) (string, string) {
			return "besoins matière", fmt.Sprintf("/customer-orders/%d/requirements", orders[r.Intn(len(orders))])
		},
		func(r *rand.Rand) (string, string) {
			return "rendement coupe", fmt.Sprintf("/cutting-orders/%d/yield", cos[r.Intn(len(cos))])
		},
		func(r *rand.Rand) (string, string) { return "journal d'audit", "/audit?limit=100" },
	}
	var mu sync.Mutex
	var all []sample
	var wg sync.WaitGroup
	end := time.Now().Add(dur)
	fmt.Printf("Mesure : %d postes simultanés pendant %s sur %s\n", n, dur, base)
	for w := 0; w < n; w++ {
		wg.Add(1)
		go func(seed int64) {
			defer wg.Done()
			r := rand.New(rand.NewSource(seed))
			cc := &client{base: c.base, token: c.token, http: &http.Client{Timeout: 30 * time.Second}}
			var local []sample
			for time.Now().Before(end) {
				name, path := reads[r.Intn(len(reads))](r)
				code, _, d, err := cc.do("GET", path, nil)
				if err != nil {
					code = 0
				}
				local = append(local, sample{name, d, code})
				time.Sleep(time.Duration(50+r.Intn(150)) * time.Millisecond) // rythme d'un utilisateur rapide
			}
			mu.Lock()
			all = append(all, local...)
			mu.Unlock()
		}(int64(w))
	}
	wg.Wait()
	by := map[string][]sample{}
	for _, s := range all {
		by[s.name] = append(by[s.name], s)
	}
	names := make([]string, 0, len(by))
	for k := range by {
		names = append(names, k)
	}
	sort.Strings(names)
	pct := func(ds []time.Duration, p float64) time.Duration { return ds[int(float64(len(ds)-1)*p)] }
	fmt.Printf("%-22s %7s %8s %8s %8s %6s\n", "Écran / requête", "appels", "médiane", "p95", "max", "erreurs")
	worst := time.Duration(0)
	for _, k := range names {
		var ds []time.Duration
		errs := 0
		for _, s := range by[k] {
			ds = append(ds, s.d)
			if s.code != 200 {
				errs++
			}
		}
		sort.Slice(ds, func(i, j int) bool { return ds[i] < ds[j] })
		p95 := pct(ds, 0.95)
		if p95 > worst {
			worst = p95
		}
		fmt.Printf("%-22s %7d %8s %8s %8s %6d\n", k, len(ds), pct(ds, 0.5).Round(time.Millisecond), p95.Round(time.Millisecond),
			ds[len(ds)-1].Round(time.Millisecond), errs)
	}
	verdict := "CONFORME"
	if worst > 500*time.Millisecond {
		verdict = "NON CONFORME"
	}
	fmt.Printf("Exigence < 500 ms (p95) : %s (pire p95 %s, %d appels)\n", verdict, worst.Round(time.Millisecond), len(all))
	if verdict != "CONFORME" {
		os.Exit(3)
	}
}
