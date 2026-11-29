package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/belloumi79/Mini-ERP-textile/server/internal/auth"
	"github.com/belloumi79/Mini-ERP-textile/server/internal/db"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

// Resource décrit un référentiel exposé en CRUD générique.
// Les noms de table et de colonnes sont des constantes du code (jamais issus de la requête),
// et les valeurs passent par jsonb_populate_record : PostgreSQL fait le typage.
type Resource struct {
	Path     string   // segment d'URL
	Table    string   // table PostgreSQL
	Fields   []string // colonnes modifiables
	Required []string // obligatoires à la création
	Search   []string // colonnes texte pour ?q=
	Filters  []string // colonnes filtrables par égalité (?article_id=3)
	Order    string   // tri par défaut
	Write    []string // rôles autorisés en écriture (ADMIN toujours autorisé)
	NoDelete bool
	ReadOnly bool // consultation seule (écritures par les points d'accès métier)
}

var (
	refRoles     = []string{auth.RoleDirection}
	prodRoles    = []string{auth.RoleDirection, auth.RoleChefProduction}
	storeRoles   = []string{auth.RoleDirection, auth.RoleMagasinier}
	transitRoles = []string{auth.RoleDirection, auth.RoleTransit}
)

var resources = []Resource{
	{Path: "size-grids", Table: "size_grids", Fields: []string{"code", "label", "active"},
		Required: []string{"code", "label"}, Search: []string{"code", "label"}, Order: "code", Write: prodRoles},
	{Path: "size-grid-items", Table: "size_grid_items", Fields: []string{"grid_id", "size_code", "position"},
		Required: []string{"grid_id", "size_code"}, Filters: []string{"grid_id"}, Order: "grid_id, position, id", Write: prodRoles},
	{Path: "colors", Table: "colors", Fields: []string{"code", "label", "pantone", "active"},
		Required: []string{"code", "label"}, Search: []string{"code", "label", "pantone"}, Order: "code", Write: prodRoles},
	{Path: "article-families", Table: "article_families", Fields: []string{"code", "label"},
		Required: []string{"code", "label"}, Search: []string{"code", "label"}, Order: "code", Write: prodRoles},
	{Path: "seasons", Table: "seasons", Fields: []string{"code", "label", "year"},
		Required: []string{"code", "label"}, Search: []string{"code", "label"}, Order: "year DESC NULLS LAST, code", Write: refRoles},
	{Path: "customers", Table: "customers",
		Fields:   []string{"code", "name", "country", "address", "vat_number", "email", "phone", "currency", "active"},
		Required: []string{"code", "name"}, Search: []string{"code", "name", "country"}, Filters: []string{"active"},
		Order: "name", Write: refRoles},
	{Path: "suppliers", Table: "suppliers",
		Fields:   []string{"code", "name", "kind", "country", "address", "vat_number", "email", "phone", "active"},
		Required: []string{"code", "name", "kind"}, Search: []string{"code", "name", "country"}, Filters: []string{"kind", "active"},
		Order: "name", Write: append([]string{auth.RoleTransit}, storeRoles...)},
	{Path: "materials", Table: "materials",
		Fields: []string{"code", "label", "category", "unit", "width_cm", "weight_gsm", "composition",
			"hs_code", "default_supplier_id", "roll_tracked", "active"},
		Required: []string{"code", "label", "category", "unit"}, Search: []string{"code", "label", "composition", "hs_code"},
		Filters: []string{"category", "default_supplier_id", "active"}, Order: "code",
		Write: []string{auth.RoleDirection, auth.RoleMagasinier, auth.RoleChefProduction}},
	{Path: "warehouses", Table: "warehouses", Fields: []string{"code", "label", "kind", "active"},
		Required: []string{"code", "label", "kind"}, Search: []string{"code", "label"}, Filters: []string{"kind"},
		Order: "code", Write: storeRoles},
	{Path: "workstations", Table: "workstations", Fields: []string{"code", "label", "kind", "active"},
		Required: []string{"code", "label", "kind"}, Search: []string{"code", "label"}, Filters: []string{"kind"},
		Order: "code", Write: prodRoles},
	{Path: "articles", Table: "articles",
		Fields: []string{"code", "customer_ref", "label", "description", "customer_id", "season_id",
			"family_id", "size_grid_id", "hs_code", "active"},
		Required: []string{"code", "label", "size_grid_id"}, Search: []string{"code", "customer_ref", "label"},
		Filters: []string{"customer_id", "season_id", "family_id", "size_grid_id", "active"}, Order: "code", Write: prodRoles},
	{Path: "article-colors", Table: "article_colors", Fields: []string{"article_id", "color_id"},
		Required: []string{"article_id", "color_id"}, Filters: []string{"article_id", "color_id"}, Order: "article_id, id", Write: prodRoles},
	{Path: "article-variants", Table: "article_variants",
		Fields:   []string{"article_id", "color_id", "size_item_id", "sku", "barcode", "active"},
		Required: []string{"article_id", "color_id", "size_item_id", "sku"}, Search: []string{"sku", "barcode"},
		Filters: []string{"article_id", "color_id", "size_item_id", "active"}, Order: "article_id, color_id, size_item_id", Write: prodRoles},
	{Path: "bom-lines", Table: "bom_lines",
		Fields:   []string{"article_id", "material_id", "color_id", "size_item_id", "consumption", "waste_rate", "placement", "notes"},
		Required: []string{"article_id", "material_id", "consumption"}, Filters: []string{"article_id", "material_id", "color_id"},
		Order: "article_id, material_id, id", Write: prodRoles},
	// Phase 2 (déjà exposés : dossiers douaniers, saisie simple)
	{Path: "customs-files", Table: "customs_files",
		Fields: []string{"file_number", "dum_number", "regime", "supplier_id", "declaration_date", "customs_office",
			"clearance_deadline", "status", "notes"},
		Required: []string{"file_number", "regime"}, Search: []string{"file_number", "dum_number"},
		Filters: []string{"supplier_id", "status", "regime"}, Order: "declaration_date DESC NULLS LAST, id DESC", Write: transitRoles},
	{Path: "customs-file-lines", Table: "customs_file_lines",
		Fields:   []string{"customs_file_id", "material_id", "quantity", "unit", "value", "currency", "hs_code"},
		Required: []string{"customs_file_id", "material_id", "quantity", "unit"}, Filters: []string{"customs_file_id", "material_id"},
		Order: "customs_file_id, id", Write: transitRoles},
	{Path: "waste-declarations", Table: "waste_declarations",
		Fields:   []string{"customs_file_id", "material_id", "kind", "quantity", "declared_on", "reference", "notes"},
		Required: []string{"customs_file_id", "material_id", "kind", "quantity"}, Search: []string{"reference"},
		Filters: []string{"customs_file_id", "material_id", "kind"}, Order: "declared_on DESC, id DESC", Write: transitRoles},

	// Phase 2 : magasin
	{Path: "receipts", Table: "receipts",
		Fields:   []string{"number", "receipt_date", "supplier_id", "customs_file_id", "warehouse_id", "notes"},
		Required: []string{"number", "supplier_id", "warehouse_id"}, Search: []string{"number", "notes"},
		Filters: []string{"supplier_id", "customs_file_id", "warehouse_id", "status"},
		Order: "receipt_date DESC, id DESC", Write: storeRoles},
	{Path: "receipt-lines", Table: "receipt_lines",
		Fields: []string{"receipt_id", "material_id", "color_id", "lot_number", "quantity_declared", "quantity_received",
			"customs_file_line_id"},
		Required: []string{"receipt_id", "material_id", "quantity_declared", "quantity_received"},
		Filters:  []string{"receipt_id", "material_id"}, Order: "receipt_id, id", Write: storeRoles},
	{Path: "fabric-rolls", Table: "fabric_rolls",
		Fields: []string{"roll_number", "material_id", "color_id", "dye_lot", "width_cm", "length_declared_m",
			"length_measured_m", "weight_declared_kg", "weight_measured_kg", "receipt_line_id"},
		Required: []string{"roll_number", "material_id", "receipt_line_id"}, Search: []string{"roll_number", "dye_lot"},
		Filters: []string{"material_id", "color_id", "dye_lot", "warehouse_id", "status", "customs_file_id", "receipt_line_id"},
		Order: "roll_number", Write: storeRoles},
	{Path: "inventories", Table: "inventories", Fields: []string{"number", "inventory_date", "warehouse_id", "notes"},
		Required: []string{"number", "warehouse_id"}, Search: []string{"number"}, Filters: []string{"warehouse_id", "status"},
		Order: "inventory_date DESC, id DESC", Write: storeRoles},
	{Path: "inventory-lines", Table: "inventory_lines",
		Fields:   []string{"inventory_id", "material_id", "color_id", "roll_id", "customs_file_id", "counted_qty"},
		Required: []string{"inventory_id", "material_id"}, Filters: []string{"inventory_id", "material_id", "roll_id"},
		Order: "inventory_id, id", Write: storeRoles},
	{Path: "stock-movements", Table: "stock_movements", ReadOnly: true,
		Search:  []string{"voucher_number", "notes"},
		Filters: []string{"kind", "material_id", "color_id", "roll_id", "customs_file_id", "from_warehouse_id", "to_warehouse_id", "document_type", "document_id", "voucher_number"},
		Order:   "id DESC"},

	// Phase 3 : commandes, coupe, atelier, expéditions
	{Path: "customer-orders", Table: "customer_orders",
		Fields: []string{"number", "customer_id", "customer_po", "order_date", "commitment_date", "ship_date", "incoterm", "currency", "notes"},
		Required: []string{"number", "customer_id"}, Search: []string{"number", "customer_po"},
		Filters: []string{"customer_id", "status"}, Order: "order_date DESC, id DESC", Write: salesRoles},
	{Path: "customer-order-lines", Table: "customer_order_lines", Fields: []string{"order_id", "variant_id", "quantity", "unit_price"},
		Required: []string{"order_id", "variant_id", "quantity"}, Filters: []string{"order_id", "variant_id"},
		Order: "order_id, id", Write: salesRoles},
	{Path: "cutting-orders", Table: "cutting_orders",
		Fields: []string{"number", "order_id", "article_id", "color_id", "material_id", "planned_date", "marker_length_m", "plies",
			"ply_allowance_m", "notes"},
		Required: []string{"number", "article_id", "color_id"}, Search: []string{"number"},
		Filters: []string{"order_id", "article_id", "color_id", "status"}, Order: "id DESC", Write: prodRoles},
	{Path: "cutting-order-sizes", Table: "cutting_order_sizes", Fields: []string{"cutting_order_id", "size_item_id", "ratio", "planned_qty"},
		Required: []string{"cutting_order_id", "size_item_id"}, Filters: []string{"cutting_order_id"},
		Order: "cutting_order_id, id", Write: prodRoles},
	{Path: "cutting-order-rolls", Table: "cutting_order_rolls", ReadOnly: true, Filters: []string{"cutting_order_id", "roll_id"}, Order: "id"},
	{Path: "cut-bundles", Table: "cut_bundles", ReadOnly: true, Search: []string{"bundle_code"},
		Filters: []string{"cutting_order_id", "variant_id"}, Order: "bundle_code"},
	{Path: "production-events", Table: "production_events", ReadOnly: true,
		Filters: []string{"stage", "bundle_id", "cutting_order_id", "variant_id", "workstation_id", "user_id"}, Order: "id DESC"},
	{Path: "shipments", Table: "shipments",
		Fields: []string{"number", "customer_id", "ship_date", "invoice_number", "export_declaration", "transport_mode", "container_number", "notes"},
		Required: []string{"number", "customer_id"}, Search: []string{"number", "invoice_number", "export_declaration", "container_number"},
		Filters: []string{"customer_id", "status"}, Order: "id DESC", Write: shipRoles},
	{Path: "shipment-cartons", Table: "shipment_cartons", Fields: []string{"shipment_id", "carton_number", "gross_kg", "net_kg", "dimensions_cm"},
		Required: []string{"shipment_id", "carton_number"}, Filters: []string{"shipment_id"}, Order: "shipment_id, carton_number", Write: shipRoles},
	{Path: "shipment-lines", Table: "shipment_lines", Fields: []string{"shipment_id", "carton_id", "order_line_id", "variant_id", "quantity"},
		Required: []string{"shipment_id", "variant_id", "quantity"}, Filters: []string{"shipment_id", "carton_id", "order_line_id"},
		Order: "shipment_id, id", Write: shipRoles},
	{Path: "export-imputations", Table: "export_imputations", ReadOnly: true,
		Filters: []string{"shipment_id", "customs_file_id", "material_id"}, Order: "id DESC"},
}

func (s *Server) mountResource(g *gin.RouterGroup, r Resource) {
	base := "/" + r.Path
	g.GET(base, func(c *gin.Context) { s.listResource(c, r) })
	g.GET(base+"/:id", func(c *gin.Context) { s.getResource(c, r) })
	if r.ReadOnly {
		return
	}
	w := requireRole(r.Write...)
	g.POST(base, w, func(c *gin.Context) { s.createResource(c, r) })
	g.PATCH(base+"/:id", w, func(c *gin.Context) { s.updateResource(c, r) })
	if !r.NoDelete {
		g.DELETE(base+"/:id", w, func(c *gin.Context) { s.deleteResource(c, r) })
	}
}

func (s *Server) listResource(c *gin.Context, r Resource) {
	limit, offset := paging(c)
	where := " WHERE true"
	var args []any
	if q := strings.TrimSpace(c.Query("q")); q != "" && len(r.Search) > 0 {
		args = append(args, "%"+q+"%")
		var ors []string
		for _, col := range r.Search {
			ors = append(ors, "t."+col+" ILIKE $"+strconv.Itoa(len(args)))
		}
		where += " AND (" + strings.Join(ors, " OR ") + ")"
	}
	for _, f := range r.Filters {
		if v, ok := c.GetQuery(f); ok {
			if v == "null" {
				where += " AND t." + f + " IS NULL"
				continue
			}
			args = append(args, v)
			where += " AND t." + f + "::text = $" + strconv.Itoa(len(args))
		}
	}
	var total int64
	if err := s.DB.QueryRow(c, "SELECT count(*) FROM "+r.Table+" t"+where, args...).Scan(&total); err != nil {
		fail(c, err)
		return
	}
	args = append(args, limit, offset)
	sql := "SELECT to_jsonb(t) FROM " + r.Table + " t" + where + " ORDER BY " + r.Order +
		" LIMIT $" + strconv.Itoa(len(args)-1) + " OFFSET $" + strconv.Itoa(len(args))
	items, err := queryJSON(c, s.DB, sql, args...)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "limit": limit, "offset": offset})
}

func parseID(c *gin.Context) (int64, error) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, notFound()
	}
	return id, nil
}

func (s *Server) getResource(c *gin.Context, r Resource) {
	id, err := parseID(c)
	if err != nil {
		fail(c, err)
		return
	}
	var b []byte
	if err := s.DB.QueryRow(c, "SELECT to_jsonb(t) FROM "+r.Table+" t WHERE t.id=$1", id).Scan(&b); err != nil {
		fail(c, err)
		return
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", b)
}

// pickFields garde uniquement les colonnes autorisées présentes dans le corps JSON.
func pickFields(c *gin.Context, r Resource) (map[string]json.RawMessage, []string, error) {
	var body map[string]json.RawMessage
	dec := json.NewDecoder(c.Request.Body)
	if err := dec.Decode(&body); err != nil {
		return nil, nil, badRequest("Corps JSON invalide")
	}
	clean := map[string]json.RawMessage{}
	var cols []string
	for _, f := range r.Fields {
		if v, ok := body[f]; ok {
			// une chaîne vide vaut NULL (évite les erreurs de format sur dates / nombres)
			if bytes.Equal(bytes.TrimSpace(v), []byte(`""`)) {
				v = json.RawMessage("null")
			}
			clean[f] = v
			cols = append(cols, f)
		}
	}
	return clean, cols, nil
}

func (s *Server) createResource(c *gin.Context, r Resource) {
	data, cols, err := pickFields(c, r)
	if err != nil {
		fail(c, err)
		return
	}
	for _, req := range r.Required {
		if v, ok := data[req]; !ok || string(v) == "null" {
			fail(c, badRequest("Champ obligatoire manquant: "+req))
			return
		}
	}
	payload, _ := json.Marshal(data)
	list := strings.Join(cols, ", ")
	sql := "INSERT INTO " + r.Table + " (" + list + ") SELECT " + list +
		" FROM jsonb_populate_record(NULL::" + r.Table + ", $1::jsonb) RETURNING to_jsonb(" + r.Table + ".*)"
	var out []byte
	err = db.WithTx(c, s.DB, userID(c), func(tx pgx.Tx) error {
		return tx.QueryRow(c, sql, payload).Scan(&out)
	})
	if err != nil {
		fail(c, err)
		return
	}
	c.Data(http.StatusCreated, "application/json; charset=utf-8", out)
}

func (s *Server) updateResource(c *gin.Context, r Resource) {
	id, err := parseID(c)
	if err != nil {
		fail(c, err)
		return
	}
	data, cols, err := pickFields(c, r)
	if err != nil {
		fail(c, err)
		return
	}
	if len(cols) == 0 {
		fail(c, badRequest("Aucun champ modifiable fourni"))
		return
	}
	for _, req := range r.Required {
		if v, ok := data[req]; ok && string(v) == "null" {
			fail(c, badRequest("Champ obligatoire: "+req))
			return
		}
	}
	payload, _ := json.Marshal(data)
	list := strings.Join(cols, ", ")
	sql := "UPDATE " + r.Table + " SET (" + list + ") = (SELECT " + list +
		" FROM jsonb_populate_record(NULL::" + r.Table + ", $1::jsonb)) WHERE id=$2 RETURNING to_jsonb(" + r.Table + ".*)"
	if len(cols) == 1 {
		sql = "UPDATE " + r.Table + " SET " + list + " = (SELECT " + list +
			" FROM jsonb_populate_record(NULL::" + r.Table + ", $1::jsonb)) WHERE id=$2 RETURNING to_jsonb(" + r.Table + ".*)"
	}
	var out []byte
	err = db.WithTx(c, s.DB, userID(c), func(tx pgx.Tx) error {
		return tx.QueryRow(c, sql, payload, id).Scan(&out)
	})
	if err != nil {
		fail(c, err)
		return
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", out)
}

func (s *Server) deleteResource(c *gin.Context, r Resource) {
	id, err := parseID(c)
	if err != nil {
		fail(c, err)
		return
	}
	err = db.WithTx(c, s.DB, userID(c), func(tx pgx.Tx) error {
		tag, err := tx.Exec(c, "DELETE FROM "+r.Table+" WHERE id=$1", id)
		if err == nil && tag.RowsAffected() == 0 {
			return notFound()
		}
		return err
	})
	if err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
