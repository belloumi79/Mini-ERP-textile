package api_test

import (
	"fmt"
	"math"
	"testing"
)

func num(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case string:
		var f float64
		fmt.Sscan(x, &f)
		return f
	}
	return math.NaN()
}

func near(t *testing.T, what string, got any, want float64) {
	t.Helper()
	if math.Abs(num(got)-want) > 0.001 {
		t.Fatalf("%s : attendu %.3f, reçu %v", what, want, got)
	}
}

func TestPhase2Stock(t *testing.T) {
	e := setup(t)
	admin, _ := e.login("admin", "Admin#2026!")
	e.must(201, "POST", "/users", admin, map[string]string{"username": "mag", "full_name": "Magasin", "role": "MAGASINIER", "password": "Magasin#2026"})
	e.must(201, "POST", "/users", admin, map[string]string{"username": "coupe", "full_name": "Coupe", "role": "CHEF_PRODUCTION", "password": "Coupe#2026!"})
	e.must(201, "POST", "/users", admin, map[string]string{"username": "transit", "full_name": "Transit", "role": "TRANSIT", "password": "Transit#2026"})
	mag, _ := e.login("mag", "Magasin#2026")
	coupe, _ := e.login("coupe", "Coupe#2026!")
	transit, _ := e.login("transit", "Transit#2026")

	whMag := id(e.must(201, "POST", "/warehouses", mag, map[string]any{"code": "MAG", "label": "Magasin tissus", "kind": "MAGASIN"}))
	whCpe := id(e.must(201, "POST", "/warehouses", mag, map[string]any{"code": "CPE", "label": "Salle de coupe", "kind": "COUPE"}))
	whChu := id(e.must(201, "POST", "/warehouses", mag, map[string]any{"code": "CHU", "label": "Chutes", "kind": "CHUTES"}))
	sup := id(e.must(201, "POST", "/suppliers", mag, map[string]any{"code": "F-IT", "name": "Tessitura", "kind": "ETRANGER"}))
	navy := id(e.must(201, "POST", "/colors", admin, map[string]any{"code": "NAV", "label": "Marine"}))
	fab := id(e.must(201, "POST", "/materials", mag, map[string]any{"code": "TIS", "label": "Popeline", "category": "TISSU", "unit": "M", "roll_tracked": true}))
	btn := id(e.must(201, "POST", "/materials", mag, map[string]any{"code": "BTN", "label": "Bouton", "category": "BOUTON", "unit": "PCE"}))

	at1 := id(e.must(201, "POST", "/customs-files", transit, map[string]any{"file_number": "AT-1", "dum_number": "DUM-1", "regime": "AT", "declaration_date": "2026-10-01"}))
	at2 := id(e.must(201, "POST", "/customs-files", transit, map[string]any{"file_number": "AT-2", "regime": "AT", "declaration_date": "2026-11-01"}))
	e.must(201, "POST", "/customs-file-lines", transit, map[string]any{"customs_file_id": at1, "material_id": fab, "quantity": 300, "unit": "M"})
	e.must(201, "POST", "/customs-file-lines", transit, map[string]any{"customs_file_id": at1, "material_id": btn, "quantity": 1000, "unit": "PCE"})
	e.must(201, "POST", "/customs-file-lines", transit, map[string]any{"customs_file_id": at2, "material_id": btn, "quantity": 500, "unit": "PCE"})

	// --- bon d'entrée 1 ---
	r1 := id(e.must(201, "POST", "/receipts", mag, map[string]any{"number": "BE-001", "supplier_id": sup, "customs_file_id": at1, "warehouse_id": whMag}))
	e.must(403, "POST", "/receipts", coupe, map[string]any{"number": "BE-X", "supplier_id": sup, "warehouse_id": whMag})
	lFab := id(e.must(201, "POST", "/receipt-lines", mag, map[string]any{"receipt_id": r1, "material_id": fab, "color_id": navy, "quantity_declared": 300, "quantity_received": 0}))
	e.must(201, "POST", "/receipt-lines", mag, map[string]any{"receipt_id": r1, "material_id": btn, "quantity_declared": 1000, "quantity_received": 990})
	e.must(400, "POST", fmt.Sprintf("/receipts/%d/validate", r1), mag, nil) // rouleaux manquants

	rl1 := id(e.must(201, "POST", "/fabric-rolls", mag, map[string]any{"roll_number": "RL1", "material_id": fab, "dye_lot": "B12", "width_cm": 150,
		"length_declared_m": 100, "length_measured_m": 98.5, "receipt_line_id": lFab}))
	rl2 := id(e.must(201, "POST", "/fabric-rolls", mag, map[string]any{"roll_number": "RL2", "material_id": fab, "dye_lot": "B12",
		"length_declared_m": 100, "length_measured_m": 100, "receipt_line_id": lFab}))
	rl3 := id(e.must(201, "POST", "/fabric-rolls", mag, map[string]any{"roll_number": "RL3", "material_id": fab, "dye_lot": "B13",
		"length_declared_m": 100, "receipt_line_id": lFab}))

	v := e.must(200, "POST", fmt.Sprintf("/receipts/%d/validate", r1), mag, nil)
	if num(v["movements"]) != 4 || len(v["warnings"].([]any)) != 2 {
		t.Fatalf("validation BE-001 : %v", v)
	}
	line := e.must(200, "GET", fmt.Sprintf("/receipt-lines/%d", lFab), mag, nil)
	near(t, "quantité reçue tissu", line["quantity_received"], 298.5)
	e.must(400, "PATCH", fmt.Sprintf("/receipt-lines/%d", lFab), mag, map[string]any{"quantity_received": 1})
	e.must(400, "POST", "/fabric-rolls", mag, map[string]any{"roll_number": "RL9", "material_id": fab, "receipt_line_id": lFab})
	e.must(400, "POST", fmt.Sprintf("/receipts/%d/validate", r1), mag, nil)
	e.must(400, "POST", fmt.Sprintf("/receipts/%d/cancel", r1), mag, nil)
	e.must(400, "DELETE", fmt.Sprintf("/receipts/%d", r1), mag, nil)
	e.must(200, "PATCH", fmt.Sprintf("/receipts/%d", r1), mag, map[string]any{"notes": "contrôle qualité OK"})
	roll := e.must(200, "GET", fmt.Sprintf("/fabric-rolls/%d", rl1), mag, nil)
	if roll["status"] != "EN_STOCK" || num(roll["customs_file_id"]) != float64(at1) || num(roll["color_id"]) != float64(navy) {
		t.Fatalf("rouleau après réception : %v", roll)
	}
	e.must(400, "PATCH", fmt.Sprintf("/fabric-rolls/%d", rl1), mag, map[string]any{"length_measured_m": 120})
	e.must(200, "PATCH", fmt.Sprintf("/fabric-rolls/%d", rl1), mag, map[string]any{"dye_lot": "B12-bis"})

	// --- bon d'entrée 2 (dossier AT-2) ---
	r2 := id(e.must(201, "POST", "/receipts", mag, map[string]any{"number": "BE-002", "supplier_id": sup, "customs_file_id": at2, "warehouse_id": whMag}))
	e.must(201, "POST", "/receipt-lines", mag, map[string]any{"receipt_id": r2, "material_id": btn, "quantity_declared": 500, "quantity_received": 500})
	e.must(200, "POST", fmt.Sprintf("/receipts/%d/validate", r2), mag, nil)

	stock := e.must(200, "GET", fmt.Sprintf("/stock?warehouse_id=%d", whMag), coupe, nil)
	for _, it := range stock["items"].([]any) {
		m := it.(map[string]any)
		switch m["material_code"] {
		case "TIS":
			near(t, "stock tissu", m["quantity"], 298.5)
			near(t, "nb rouleaux", m["rolls"], 3)
		case "BTN":
			near(t, "stock boutons", m["quantity"], 1490)
		}
	}

	// --- sortie vers la coupe : rouleau entier + boutons en FIFO ---
	bs := e.must(201, "POST", "/stock/vouchers", coupe, map[string]any{"kind": "SORTIE_COUPE", "from_warehouse_id": whMag, "to_warehouse_id": whCpe,
		"lines": []map[string]any{{"roll_id": rl1}, {"material_id": btn, "quantity": 1200}}})
	mv := bs["movements"].([]any)
	if len(mv) != 3 {
		t.Fatalf("3 mouvements attendus : %v", bs)
	}
	b1, b2 := mv[1].(map[string]any), mv[2].(map[string]any)
	if num(b1["customs_file_id"]) != float64(at1) || num(b2["customs_file_id"]) != float64(at2) {
		t.Fatalf("FIFO par dossier : %v / %v", b1, b2)
	}
	near(t, "FIFO lot 1", b1["quantity"], 990)
	near(t, "FIFO lot 2", b2["quantity"], 210)
	e.must(400, "POST", "/stock/vouchers", coupe, map[string]any{"kind": "SORTIE_COUPE", "from_warehouse_id": whMag, "to_warehouse_id": whCpe,
		"lines": []map[string]any{{"material_id": btn, "quantity": 400}}}) // 290 restants
	e.must(400, "POST", "/stock/vouchers", coupe, map[string]any{"kind": "SORTIE_COUPE", "from_warehouse_id": whMag, "to_warehouse_id": whCpe,
		"lines": []map[string]any{{"material_id": fab, "quantity": 10}}}) // tissu suivi au rouleau
	e.must(400, "POST", "/stock/vouchers", coupe, map[string]any{"kind": "SORTIE_COUPE", "from_warehouse_id": whMag, "to_warehouse_id": whCpe,
		"lines": []map[string]any{{"roll_id": rl1}}}) // déjà en coupe
	e.must(400, "POST", "/stock/vouchers", coupe, map[string]any{"kind": "CHUTE", "from_warehouse_id": whCpe, "to_warehouse_id": whMag,
		"lines": []map[string]any{{"material_id": btn, "quantity": 1}}}) // chute hors dépôt CHUTES
	e.must(403, "POST", "/stock/vouchers", transit, map[string]any{"kind": "SORTIE_COUPE", "from_warehouse_id": whMag, "to_warehouse_id": whCpe,
		"lines": []map[string]any{{"material_id": btn, "quantity": 1}}})

	// --- retour de coupe : 30,5 m rendus, 68 m consommés ---
	e.must(400, "POST", "/stock/vouchers", coupe, map[string]any{"kind": "RETOUR", "from_warehouse_id": whCpe, "to_warehouse_id": whMag,
		"lines": []map[string]any{{"roll_id": rl1, "quantity": 99}}})
	ret := e.must(201, "POST", "/stock/vouchers", coupe, map[string]any{"kind": "RETOUR", "from_warehouse_id": whCpe, "to_warehouse_id": whMag,
		"lines": []map[string]any{{"roll_id": rl1, "quantity": 30.5}}})
	if len(ret["movements"].([]any)) != 2 {
		t.Fatalf("retour : %v", ret)
	}
	roll = e.must(200, "GET", fmt.Sprintf("/fabric-rolls/%d", rl1), mag, nil)
	near(t, "reste rouleau", roll["remaining_m"], 30.5)
	if roll["status"] != "EN_STOCK" || num(roll["warehouse_id"]) != float64(whMag) {
		t.Fatalf("rouleau après retour : %v", roll)
	}
	hist := e.must(200, "GET", fmt.Sprintf("/fabric-rolls/%d/history", rl1), mag, nil)
	if num(hist["total"]) != 4 {
		t.Fatalf("historique rouleau : %v", hist)
	}

	// chute de 15 boutons de la coupe vers le dépôt chutes
	e.must(201, "POST", "/stock/vouchers", coupe, map[string]any{"kind": "CHUTE", "from_warehouse_id": whCpe, "to_warehouse_id": whChu,
		"lines": []map[string]any{{"material_id": btn, "quantity": 15, "customs_file_id": at1}}})

	// --- apurement ---
	cl := e.must(200, "GET", fmt.Sprintf("/customs/clearance?customs_file_id=%d", at1), transit, nil)
	for _, it := range cl["items"].([]any) {
		m := it.(map[string]any)
		switch m["material_code"] {
		case "TIS":
			near(t, "importé", m["imported_qty"], 300)
			near(t, "reçu", m["received_qty"], 298.5)
			near(t, "consommé", m["consumed_qty"], 68)
			near(t, "en stock", m["in_stock_qty"], 230.5)
			near(t, "reliquat (rien exporté)", m["remaining_qty"], 300)
			near(t, "consommation non justifiée", m["unjustified_qty"], 68)
		case "BTN":
			near(t, "boutons en stock hors chutes", m["in_stock_qty"], 975)
		}
	}
	lots := e.must(200, "GET", fmt.Sprintf("/stock/lots?warehouse_id=%d&material_id=%d", whCpe, btn), mag, nil)
	if num(lots["total"]) != 2 {
		t.Fatalf("lots en coupe : %v", lots)
	}

	// --- inventaire du magasin ---
	inv := id(e.must(201, "POST", "/inventories", mag, map[string]any{"number": "INV-2026-11", "warehouse_id": whMag}))
	snap := e.must(200, "POST", fmt.Sprintf("/inventories/%d/snapshot", inv), mag, nil)
	if num(snap["lines"]) != 4 { // 3 rouleaux + boutons du lot AT-2
		t.Fatalf("snapshot : %v", snap)
	}
	e.must(409, "POST", fmt.Sprintf("/inventories/%d/snapshot", inv), mag, nil)
	e.must(400, "POST", fmt.Sprintf("/inventories/%d/validate", inv), mag, nil) // rien compté
	lines := e.must(200, "GET", fmt.Sprintf("/inventory-lines?inventory_id=%d", inv), mag, nil)
	for _, it := range lines["items"].([]any) {
		l := it.(map[string]any)
		counted := num(l["theoretical_qty"])
		if l["roll_id"] != nil && int64(num(l["roll_id"])) == rl2 {
			counted = 99
		}
		if l["roll_id"] == nil {
			counted = 285
		}
		e.must(200, "PATCH", fmt.Sprintf("/inventory-lines/%d", int64(num(l["id"]))), mag, map[string]any{"counted_qty": counted})
	}
	res := e.must(200, "POST", fmt.Sprintf("/inventories/%d/validate", inv), mag, nil)
	if len(res["adjustments"].([]any)) != 2 {
		t.Fatalf("ajustements : %v", res)
	}
	roll = e.must(200, "GET", fmt.Sprintf("/fabric-rolls/%d", rl2), mag, nil)
	near(t, "RL2 après inventaire", roll["remaining_m"], 99)
	_ = rl3
	e.must(400, "PATCH", fmt.Sprintf("/inventory-lines/%d", int64(num(lines["items"].([]any)[0].(map[string]any)["id"]))), mag, map[string]any{"counted_qty": 1})
	stock = e.must(200, "GET", fmt.Sprintf("/stock?warehouse_id=%d&material_id=%d", whMag, btn), mag, nil)
	near(t, "boutons après inventaire", stock["items"].([]any)[0].(map[string]any)["quantity"], 285)

	// mouvements : consultation seule
	mvs := e.must(200, "GET", "/stock-movements?kind=AJUSTEMENT_INVENTAIRE", mag, nil)
	if num(mvs["total"]) != 2 {
		t.Fatalf("mouvements d'ajustement : %v", mvs["total"])
	}
	e.must(404, "POST", "/stock-movements", admin, map[string]any{"kind": "ENTREE"})
	if _, err := e.pool.Exec(t.Context(), `UPDATE stock_movements SET quantity = 1`); err == nil {
		t.Fatal("les mouvements doivent être non modifiables")
	}
}
