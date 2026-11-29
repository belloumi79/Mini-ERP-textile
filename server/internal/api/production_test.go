package api_test

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPhase3Production(t *testing.T) {
	e := setup(t)
	admin, _ := e.login("admin", "Admin#2026!")
	for _, u := range []map[string]string{
		{"username": "dir", "full_name": "Direction", "role": "DIRECTION", "password": "Direction#26"},
		{"username": "coupe", "full_name": "Coupe", "role": "CHEF_PRODUCTION", "password": "Coupe#2026!"},
		{"username": "mag", "full_name": "Magasin", "role": "MAGASINIER", "password": "Magasin#2026"},
		{"username": "transit", "full_name": "Transit", "role": "TRANSIT", "password": "Transit#2026"},
	} {
		e.must(201, "POST", "/users", admin, u)
	}
	dir, _ := e.login("dir", "Direction#26")
	coupe, _ := e.login("coupe", "Coupe#2026!")
	mag, _ := e.login("mag", "Magasin#2026")
	transit, _ := e.login("transit", "Transit#2026")

	whMag := id(e.must(201, "POST", "/warehouses", mag, map[string]any{"code": "MAG", "label": "Magasin", "kind": "MAGASIN"}))
	whCpe := id(e.must(201, "POST", "/warehouses", mag, map[string]any{"code": "CPE", "label": "Coupe", "kind": "COUPE"}))
	whChu := id(e.must(201, "POST", "/warehouses", mag, map[string]any{"code": "CHU", "label": "Chutes", "kind": "CHUTES"}))
	grid := id(e.must(201, "POST", "/size-grids", coupe, map[string]any{"code": "SML", "label": "S-M-L"}))
	sizes := map[string]int64{}
	for i, sz := range []string{"S", "M", "L"} {
		sizes[sz] = id(e.must(201, "POST", "/size-grid-items", coupe, map[string]any{"grid_id": grid, "size_code": sz, "position": i}))
	}
	navy := id(e.must(201, "POST", "/colors", coupe, map[string]any{"code": "NAV", "label": "Marine"}))
	cust := id(e.must(201, "POST", "/customers", dir, map[string]any{"code": "C1", "name": "Client Europe"}))
	sup := id(e.must(201, "POST", "/suppliers", mag, map[string]any{"code": "F1", "name": "Tissage", "kind": "ETRANGER"}))
	art := id(e.must(201, "POST", "/articles", coupe, map[string]any{"code": "POLO", "label": "Polo", "size_grid_id": grid, "customer_id": cust}))
	fab := id(e.must(201, "POST", "/materials", mag, map[string]any{"code": "TIS", "label": "Piqué", "category": "TISSU", "unit": "M", "roll_tracked": true}))
	btn := id(e.must(201, "POST", "/materials", mag, map[string]any{"code": "BTN", "label": "Bouton", "category": "BOUTON", "unit": "PCE"}))
	e.must(201, "POST", "/bom-lines", coupe, map[string]any{"article_id": art, "material_id": fab, "consumption": 1.2, "waste_rate": 5})
	e.must(201, "POST", "/bom-lines", coupe, map[string]any{"article_id": art, "material_id": btn, "consumption": 3})

	at1 := id(e.must(201, "POST", "/customs-files", transit, map[string]any{"file_number": "AT-1", "regime": "AT", "declaration_date": "2026-10-01"}))
	e.must(201, "POST", "/customs-file-lines", transit, map[string]any{"customs_file_id": at1, "material_id": fab, "quantity": 300, "unit": "M"})
	e.must(201, "POST", "/customs-file-lines", transit, map[string]any{"customs_file_id": at1, "material_id": btn, "quantity": 1000, "unit": "PCE"})
	r := id(e.must(201, "POST", "/receipts", mag, map[string]any{"number": "BE-1", "supplier_id": sup, "customs_file_id": at1, "warehouse_id": whMag}))
	lf := id(e.must(201, "POST", "/receipt-lines", mag, map[string]any{"receipt_id": r, "material_id": fab, "color_id": navy, "quantity_declared": 200, "quantity_received": 0}))
	e.must(201, "POST", "/receipt-lines", mag, map[string]any{"receipt_id": r, "material_id": btn, "quantity_declared": 1000, "quantity_received": 1000})
	rl1 := id(e.must(201, "POST", "/fabric-rolls", mag, map[string]any{"roll_number": "R1", "material_id": fab, "dye_lot": "B1", "length_declared_m": 100, "length_measured_m": 100, "receipt_line_id": lf}))
	rl2 := id(e.must(201, "POST", "/fabric-rolls", mag, map[string]any{"roll_number": "R2", "material_id": fab, "dye_lot": "B1", "length_declared_m": 100, "length_measured_m": 100, "receipt_line_id": lf}))
	e.must(200, "POST", fmt.Sprintf("/receipts/%d/validate", r), mag, nil)

	// --- commande par grille ---
	ord := id(e.must(201, "POST", "/customer-orders", dir, map[string]any{"number": "CMD-1", "customer_id": cust, "customer_po": "PO-77"}))
	cells := []map[string]any{
		{"color_id": navy, "size_item_id": sizes["S"], "quantity": 40, "unit_price": 6.5},
		{"color_id": navy, "size_item_id": sizes["M"], "quantity": 60, "unit_price": 6.5},
		{"color_id": navy, "size_item_id": sizes["L"], "quantity": 20, "unit_price": 6.8},
	}
	e.must(403, "PUT", fmt.Sprintf("/customer-orders/%d/matrix", ord), coupe, map[string]any{"article_id": art, "cells": cells})
	e.must(200, "PUT", fmt.Sprintf("/customer-orders/%d/matrix", ord), dir, map[string]any{"article_id": art, "cells": cells})
	e.must(200, "POST", fmt.Sprintf("/customer-orders/%d/confirm", ord), dir, nil)
	e.must(400, "PUT", fmt.Sprintf("/customer-orders/%d/matrix", ord), dir, map[string]any{"article_id": art, "cells": cells})
	mx := e.must(200, "GET", fmt.Sprintf("/customer-orders/%d/matrix", ord), coupe, nil)
	if a := mx["articles"].([]any); len(a) != 1 || len(a[0].(map[string]any)["cells"].([]any)) != 3 {
		t.Fatalf("matrice commande : %v", mx)
	}
	req := e.must(200, "GET", fmt.Sprintf("/customer-orders/%d/requirements", ord), coupe, nil)
	for _, it := range req["items"].([]any) {
		m := it.(map[string]any)
		switch m["material_code"] {
		case "TIS":
			near(t, "besoin tissu", m["required_qty"], 151.2)
			near(t, "manque tissu", m["shortage_qty"], 0)
		case "BTN":
			near(t, "besoin boutons", m["required_qty"], 360)
		}
	}

	// --- ordre de coupe ---
	co := id(e.must(201, "POST", "/cutting-orders", coupe, map[string]any{"number": "OC-1", "order_id": ord, "article_id": art, "color_id": navy,
		"material_id": fab, "marker_length_m": 6, "plies": 20, "ply_allowance_m": 0.05}))
	fill := e.must(200, "POST", fmt.Sprintf("/cutting-orders/%d/fill-from-order", co), coupe, nil)
	near(t, "tailles proposées", fill["sizes"], 3)
	e.must(400, "POST", fmt.Sprintf("/cutting-orders/%d/start", co), coupe, map[string]any{"coupe_warehouse_id": whMag, "roll_ids": []int64{rl1}})
	st := e.must(200, "POST", fmt.Sprintf("/cutting-orders/%d/start", co), coupe, map[string]any{"coupe_warehouse_id": whCpe, "roll_ids": []int64{rl1, rl2}})
	near(t, "métrage sorti", st["issued_m"], 200)
	near(t, "besoin matelas", st["theoretical_m"], 121)
	if o := e.must(200, "GET", fmt.Sprintf("/customer-orders/%d", ord), dir, nil); o["status"] != "EN_PRODUCTION" {
		t.Fatalf("commande en production attendue : %v", o["status"])
	}
	e.must(400, "PATCH", fmt.Sprintf("/cutting-orders/%d", co), coupe, map[string]any{"plies": 30})
	e.must(200, "PATCH", fmt.Sprintf("/cutting-orders/%d", co), coupe, map[string]any{"notes": "matelas OK"})

	e.must(400, "POST", fmt.Sprintf("/cutting-orders/%d/complete", co), coupe, map[string]any{ // retour sans dépôt
		"rolls": []map[string]any{{"roll_id": rl2, "returned_m": 70}}})
	done := e.must(200, "POST", fmt.Sprintf("/cutting-orders/%d/complete", co), coupe, map[string]any{
		"rolls":               []map[string]any{{"roll_id": rl1, "end_bit_m": 1.5}, {"roll_id": rl2, "returned_m": 70, "end_bit_m": 0.5}},
		"return_warehouse_id": whMag, "chutes_warehouse_id": whChu, "bundle_size": 20})
	near(t, "paquets", done["bundles"], 6)
	y := done["yield"].(map[string]any)
	near(t, "consommé", y["consumed_m"], 128)
	near(t, "efficience", y["efficiency_pct"], 94.5)
	near(t, "conso par pièce", y["consumption_per_piece_m"], 1.0667)
	roll := e.must(200, "GET", fmt.Sprintf("/fabric-rolls/%d", rl2), mag, nil)
	near(t, "R2 rendu", roll["remaining_m"], 70)
	if roll["status"] != "EN_STOCK" {
		t.Fatalf("R2 : %v", roll)
	}
	if roll = e.must(200, "GET", fmt.Sprintf("/fabric-rolls/%d", rl1), mag, nil); roll["status"] != "CONSOMME" {
		t.Fatalf("R1 : %v", roll)
	}

	// --- atelier ---
	bl := e.must(200, "GET", fmt.Sprintf("/cutting-orders/%d/bundles", co), coupe, nil)["items"].([]any)
	first := bl[0].(map[string]any)
	code := first["bundle_code"].(string)
	if first["size_code"] != "S" || code != "OC-1-001" {
		t.Fatalf("premier paquet : %v", first)
	}
	for _, stg := range []string{"ENTREE_CHAINE", "SORTIE_CHAINE", "SORTIE_FINITION"} {
		e.must(201, "POST", "/production/events", coupe, map[string]any{"bundle_code": code, "stage": stg})
	}
	e.must(400, "POST", "/production/events", coupe, map[string]any{"bundle_code": code, "stage": "SORTIE_CHAINE", "quantity": 1})
	e.must(201, "POST", "/production/events", coupe, map[string]any{"bundle_code": code, "stage": "CONTROLE_OK", "quantity": 18})
	rej := e.must(201, "POST", "/production/events", coupe, map[string]any{"bundle_code": code, "stage": "REBUT", "quantity": 2, "notes": "trou"})
	e.must(400, "POST", "/production/events", coupe, map[string]any{"bundle_code": code, "stage": "CONTROLE_OK", "quantity": 1})
	e.must(403, "POST", "/production/events", mag, map[string]any{"bundle_code": code, "stage": "CONTROLE_OK"})
	e.must(400, "POST", "/production/events", coupe, map[string]any{"bundle_code": "INCONNU", "stage": "ENTREE_CHAINE"})
	e.must(204, "DELETE", fmt.Sprintf("/production/events/%d", id(rej)), coupe, nil)
	e.must(201, "POST", "/production/events", coupe, map[string]any{"bundle_code": code, "stage": "REBUT", "quantity": 2})
	for _, b := range bl[1:] {
		c := b.(map[string]any)["bundle_code"].(string)
		for _, stg := range []string{"ENTREE_CHAINE", "SORTIE_CHAINE", "SORTIE_FINITION", "CONTROLE_OK"} {
			e.must(201, "POST", "/production/events", coupe, map[string]any{"bundle_code": c, "stage": stg})
		}
	}
	if w := e.must(200, "GET", fmt.Sprintf("/production/wip?cutting_order_id=%d&open=true", co), coupe, nil); w["total"].(float64) != 0 {
		t.Fatalf("en-cours restant : %v", w)
	}
	if d := e.must(200, "GET", "/production/daily", dir, nil); d["total"].(float64) < 4 {
		t.Fatalf("production du jour : %v", d)
	}
	prog := e.must(200, "GET", fmt.Sprintf("/customer-orders/%d/progress", ord), dir, nil)
	for _, it := range prog["items"].([]any) {
		m := it.(map[string]any)
		if m["size_code"] == "S" {
			near(t, "S contrôlés OK", m["ok_qty"], 38)
			near(t, "S rebuts", m["reject_qty"], 2)
		}
	}

	// --- expédition ---
	lines := map[string]int64{}
	for _, c := range mx["articles"].([]any)[0].(map[string]any)["cells"].([]any) {
		m := c.(map[string]any)
		for k, v := range sizes {
			if int64(m["size_item_id"].(float64)) == v {
				lines[k] = int64(m["order_line_id"].(float64))
			}
		}
	}
	sh := id(e.must(201, "POST", "/shipments", transit, map[string]any{"number": "EXP-1", "customer_id": cust, "transport_mode": "MER"}))
	e.must(200, "POST", fmt.Sprintf("/shipments/%d/pack", sh), mag, map[string]any{"order_line_id": lines["S"], "quantity": 40, "per_carton": 20, "gross_kg": 8, "net_kg": 7})
	e.must(400, "POST", fmt.Sprintf("/shipments/%d/ready", sh), mag, nil) // 38 OK seulement
	e.must(400, "POST", fmt.Sprintf("/shipments/%d/unready", sh), mag, nil) // pas prête
	e.must(204, "DELETE", fmt.Sprintf("/shipments/%d", sh), transit, nil)

	sh = id(e.must(201, "POST", "/shipments", transit, map[string]any{"number": "EXP-2", "customer_id": cust, "transport_mode": "MER"}))
	pk := e.must(200, "POST", fmt.Sprintf("/shipments/%d/pack", sh), mag, map[string]any{"order_line_id": lines["S"], "quantity": 38, "per_carton": 20, "gross_kg": 8, "net_kg": 7})
	if len(pk["cartons"].([]any)) != 2 {
		t.Fatalf("cartons S : %v", pk)
	}
	e.must(200, "POST", fmt.Sprintf("/shipments/%d/pack", sh), mag, map[string]any{"order_line_id": lines["M"], "quantity": 60, "per_carton": 30, "gross_kg": 12, "net_kg": 10.5})
	e.must(200, "POST", fmt.Sprintf("/shipments/%d/pack", sh), mag, map[string]any{"order_line_id": lines["L"], "quantity": 20, "per_carton": 20, "gross_kg": 8.4, "net_kg": 7.4})
	rd := e.must(200, "POST", fmt.Sprintf("/shipments/%d/ready", sh), mag, nil)
	if len(rd["warnings"].([]any)) != 0 {
		t.Fatalf("alertes inattendues : %v", rd)
	}
	e.must(400, "POST", fmt.Sprintf("/shipments/%d/pack", sh), mag, map[string]any{"order_line_id": lines["L"], "quantity": 1, "per_carton": 1})
	e.must(400, "POST", fmt.Sprintf("/shipments/%d/ship", sh), transit, nil) // pas de déclaration d'export
	e.must(403, "POST", fmt.Sprintf("/shipments/%d/ship", sh), mag, nil)
	e.must(200, "PATCH", fmt.Sprintf("/shipments/%d", sh), transit, map[string]any{"export_declaration": "EX-2026-0042", "invoice_number": "FA-90"})
	shp := e.must(200, "POST", fmt.Sprintf("/shipments/%d/ship", sh), transit, nil)
	if len(shp["warnings"].([]any)) != 0 || len(shp["imputations"].([]any)) != 2 {
		t.Fatalf("expédition : %v", shp)
	}
	e.must(400, "PATCH", fmt.Sprintf("/shipments/%d", sh), transit, map[string]any{"container_number": "X"})

	cl := e.must(200, "GET", fmt.Sprintf("/customs/clearance?customs_file_id=%d", at1), transit, nil)
	for _, it := range cl["items"].([]any) {
		m := it.(map[string]any)
		switch m["material_code"] {
		case "TIS":
			near(t, "tissu exporté (118 × 1,2)", m["exported_qty"], 141.6)
			near(t, "reliquat tissu", m["remaining_qty"], 158.4)
			near(t, "consommé tissu", m["consumed_qty"], 128)
		case "BTN":
			near(t, "boutons exportés", m["exported_qty"], 354)
		}
		if m["status"] != "PARTIEL" {
			t.Fatalf("statut dossier : %v", m["status"])
		}
	}
	if o := e.must(200, "GET", fmt.Sprintf("/customer-orders/%d", ord), dir, nil); o["status"] != "EN_PRODUCTION" {
		t.Fatalf("commande partiellement expédiée : %v", o["status"])
	}

	pl := e.must(200, "GET", fmt.Sprintf("/shipments/%d/packing-list", sh), transit, nil)
	head := pl["shipment"].(map[string]any)
	near(t, "cartons", head["cartons"], 5)
	near(t, "pièces", head["pieces"], 118)
	near(t, "poids brut", head["gross_kg"], 8+7.2+12+12+8.4)
	req2 := httptest.NewRequest("GET", fmt.Sprintf("/api/v1/shipments/%d/packing-list?format=csv", sh), nil)
	req2.Header.Set("Authorization", "Bearer "+transit)
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, req2)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "POLO-NAV-S;38") && !strings.Contains(w.Body.String(), "POLO-NAV-S;20") {
		t.Fatalf("CSV colisage : %d %s", w.Code, w.Body.String())
	}
}
