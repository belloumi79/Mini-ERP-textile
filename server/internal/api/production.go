package api

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/belloumi79/Mini-ERP-textile/server/internal/auth"
	"github.com/belloumi79/Mini-ERP-textile/server/internal/db"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

var (
	salesRoles = []string{auth.RoleDirection}
	shipRoles  = []string{auth.RoleDirection, auth.RoleTransit, auth.RoleMagasinier}
)

func (s *Server) mountProduction(p *gin.RouterGroup) {
	// Commandes clients
	p.POST("/customer-orders/:id/confirm", requireRole(salesRoles...), s.orderTransition("BROUILLON", "CONFIRMEE"))
	p.POST("/customer-orders/:id/draft", requireRole(salesRoles...), s.orderBackToDraft)
	p.POST("/customer-orders/:id/cancel", requireRole(salesRoles...), s.orderTransition("BROUILLON,CONFIRMEE", "ANNULEE"))
	p.POST("/customer-orders/:id/close", requireRole(salesRoles...), s.orderTransition("EN_PRODUCTION,EXPEDIEE,CONFIRMEE", "CLOTUREE"))
	p.GET("/customer-orders/:id/matrix", s.orderMatrix)
	p.PUT("/customer-orders/:id/matrix", requireRole(salesRoles...), s.saveOrderMatrix)
	p.GET("/customer-orders/:id/requirements", s.orderRequirements)
	p.GET("/customer-orders/:id/progress", s.orderProgress)

	// Coupe
	p.POST("/cutting-orders/:id/fill-from-order", requireRole(prodRoles...), s.fillCuttingFromOrder)
	p.POST("/cutting-orders/:id/start", requireRole(prodRoles...), s.startCutting)
	p.POST("/cutting-orders/:id/rolls", requireRole(prodRoles...), s.addCuttingRolls)
	p.POST("/cutting-orders/:id/complete", requireRole(prodRoles...), s.completeCutting)
	p.POST("/cutting-orders/:id/close", requireRole(prodRoles...), s.simpleStatus("cutting_orders", "COUPE", "CLOTURE", "Ordre de coupe"))
	p.POST("/cutting-orders/:id/cancel", requireRole(prodRoles...), s.simpleStatus("cutting_orders", "PLANIFIE", "ANNULE", "Ordre de coupe"))
	p.GET("/cutting-orders/:id/yield", s.cuttingYield)
	p.GET("/cutting-orders/:id/bundles", s.cuttingBundles)

	// Atelier
	p.POST("/production/events", requireRole(prodRoles...), s.postProductionEvent)
	p.DELETE("/production/events/:id", requireRole(prodRoles...), s.deleteProductionEvent)
	p.GET("/production/wip", s.productionWIP)
	p.GET("/production/daily", s.productionDaily)

	// Expéditions
	p.POST("/shipments/:id/pack", requireRole(shipRoles...), s.packShipment)
	p.POST("/shipments/:id/ready", requireRole(shipRoles...), s.shipmentReady)
	p.POST("/shipments/:id/unready", requireRole(shipRoles...), s.simpleStatus("shipments", "PRETE", "PREPARATION", "Expédition"))
	p.POST("/shipments/:id/ship", requireRole(auth.RoleDirection, auth.RoleTransit), s.shipShipment)
	p.GET("/shipments/:id/packing-list", s.packingList)
}

func internal(c *gin.Context, tx pgx.Tx) error {
	_, err := tx.Exec(c, `SELECT set_config('app.internal', 'on', true)`)
	return err
}

func (s *Server) simpleStatus(table, from, to, label string) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := parseID(c)
		if err != nil {
			fail(c, err)
			return
		}
		err = db.WithTx(c, s.DB, userID(c), func(tx pgx.Tx) error {
			if err := internal(c, tx); err != nil {
				return err
			}
			var st string
			if err := tx.QueryRow(c, `SELECT status FROM `+table+` WHERE id=$1 FOR UPDATE`, id).Scan(&st); err != nil {
				return err
			}
			if st != from {
				return badRequest(fmt.Sprintf("%s au statut %s : action impossible", label, st))
			}
			_, err := tx.Exec(c, `UPDATE `+table+` SET status=$2 WHERE id=$1`, id, to)
			return err
		})
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": to})
	}
}

// ---------------------------------------------------------------------
// Commandes
// ---------------------------------------------------------------------

func (s *Server) orderTransition(from, to string) gin.HandlerFunc {
	allowed := strings.Split(from, ",")
	return func(c *gin.Context) {
		id, err := parseID(c)
		if err != nil {
			fail(c, err)
			return
		}
		err = db.WithTx(c, s.DB, userID(c), func(tx pgx.Tx) error {
			var st string
			if err := tx.QueryRow(c, `SELECT status FROM customer_orders WHERE id=$1 FOR UPDATE`, id).Scan(&st); err != nil {
				return err
			}
			ok := false
			for _, a := range allowed {
				ok = ok || a == st
			}
			if !ok {
				return badRequest(fmt.Sprintf("Commande au statut %s : action impossible", st))
			}
			if to == "CONFIRMEE" {
				var n int
				if err := tx.QueryRow(c, `SELECT count(*) FROM customer_order_lines WHERE order_id=$1`, id).Scan(&n); err != nil {
					return err
				}
				if n == 0 {
					return badRequest("Commande sans ligne")
				}
			}
			if to == "ANNULEE" {
				var n int
				if err := tx.QueryRow(c, `SELECT count(*) FROM cutting_orders WHERE order_id=$1 AND status <> 'ANNULE'`, id).Scan(&n); err != nil {
					return err
				}
				if n > 0 {
					return badRequest("Des ordres de coupe existent : annulez-les d'abord")
				}
			}
			_, err := tx.Exec(c, `UPDATE customer_orders SET status=$2 WHERE id=$1`, id, to)
			return err
		})
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": to})
	}
}

func (s *Server) orderBackToDraft(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		fail(c, err)
		return
	}
	err = db.WithTx(c, s.DB, userID(c), func(tx pgx.Tx) error {
		var st string
		if err := tx.QueryRow(c, `SELECT status FROM customer_orders WHERE id=$1 FOR UPDATE`, id).Scan(&st); err != nil {
			return err
		}
		if st != "CONFIRMEE" {
			return badRequest("Seule une commande confirmée, pas encore en production, repasse en brouillon")
		}
		var n int
		if err := tx.QueryRow(c, `SELECT count(*) FROM cutting_orders WHERE order_id=$1 AND status <> 'ANNULE'`, id).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return badRequest("Des ordres de coupe existent pour cette commande")
		}
		_, err := tx.Exec(c, `UPDATE customer_orders SET status='BROUILLON' WHERE id=$1`, id)
		return err
	})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "BROUILLON"})
}

// orderMatrix : pour chaque article de la commande (ou article_id demandé),
// grille coloris × tailles avec commandé, coupé, contrôlé OK, expédié.
func (s *Server) orderMatrix(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		fail(c, err)
		return
	}
	extra := c.Query("article_id")
	var b []byte
	err = s.DB.QueryRow(c, `
	WITH arts AS (
	  SELECT DISTINCT v.article_id FROM customer_order_lines l JOIN article_variants v ON v.id = l.variant_id WHERE l.order_id = $1
	  UNION SELECT a.id FROM articles a WHERE a.id::text = $2
	)
	SELECT COALESCE(jsonb_agg(jsonb_build_object(
	  'article', jsonb_build_object('id', a.id, 'code', a.code, 'label', a.label),
	  'sizes', COALESCE((SELECT jsonb_agg(jsonb_build_object('id', s.id, 'size_code', s.size_code) ORDER BY s.position, s.id)
	                     FROM size_grid_items s WHERE s.grid_id = a.size_grid_id), '[]'::jsonb),
	  'colors', COALESCE((SELECT jsonb_agg(jsonb_build_object('id', col.id, 'code', col.code, 'label', col.label) ORDER BY col.code)
	                      FROM colors col WHERE col.id IN (SELECT color_id FROM article_colors WHERE article_id = a.id
	                                                       UNION SELECT color_id FROM article_variants WHERE article_id = a.id)), '[]'::jsonb),
	  'cells', COALESCE((SELECT jsonb_agg(jsonb_build_object('variant_id', p.variant_id, 'color_id', p.color_id,
	                      'size_item_id', p.size_item_id, 'order_line_id', p.order_line_id, 'ordered', p.ordered_qty,
	                      'cut', p.cut_qty, 'ok', p.ok_qty, 'rejected', p.reject_qty, 'shipped', p.shipped_qty,
	                      'unit_price', l.unit_price))
	                     FROM v_order_progress p JOIN customer_order_lines l ON l.id = p.order_line_id
	                     WHERE p.order_id = $1 AND p.article_id = a.id), '[]'::jsonb)
	) ORDER BY a.code), '[]'::jsonb)
	FROM arts JOIN articles a ON a.id = arts.article_id`, id, extra).Scan(&b)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"articles": json.RawMessage(b)})
}

type matrixCell struct {
	ColorID    int64    `json:"color_id"`
	SizeItemID int64    `json:"size_item_id"`
	Quantity   int      `json:"quantity"`
	UnitPrice  *float64 `json:"unit_price"`
}

// saveOrderMatrix enregistre une grille de quantités pour un article (commande en brouillon).
// Les variantes manquantes sont créées ; une quantité 0 supprime la ligne.
func (s *Server) saveOrderMatrix(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		fail(c, err)
		return
	}
	var in struct {
		ArticleID int64        `json:"article_id"`
		Cells     []matrixCell `json:"cells"`
	}
	if err := c.ShouldBindJSON(&in); err != nil || in.ArticleID == 0 {
		fail(c, badRequest("article_id et cells obligatoires"))
		return
	}
	var lines int
	err = db.WithTx(c, s.DB, userID(c), func(tx pgx.Tx) error {
		var st string
		if err := tx.QueryRow(c, `SELECT status FROM customer_orders WHERE id=$1 FOR UPDATE`, id).Scan(&st); err != nil {
			return err
		}
		if st != "BROUILLON" {
			return badRequest("Commande confirmée : repassez-la en brouillon pour modifier les quantités")
		}
		for _, cell := range in.Cells {
			if cell.Quantity < 0 {
				return badRequest("Quantité négative")
			}
			var variant int64
			err := tx.QueryRow(c, `
				WITH ins AS (
				  INSERT INTO article_variants (article_id, color_id, size_item_id, sku)
				  SELECT a.id, col.id, s.id, upper(a.code || '-' || col.code || '-' || s.size_code)
				  FROM articles a, colors col, size_grid_items s
				  WHERE a.id=$1 AND col.id=$2 AND s.id=$3 AND s.grid_id = a.size_grid_id
				  ON CONFLICT (article_id, color_id, size_item_id) DO NOTHING RETURNING id)
				SELECT id FROM ins UNION ALL
				SELECT id FROM article_variants WHERE article_id=$1 AND color_id=$2 AND size_item_id=$3 LIMIT 1`,
				in.ArticleID, cell.ColorID, cell.SizeItemID).Scan(&variant)
			if errors.Is(err, pgx.ErrNoRows) {
				return badRequest("Taille hors de la grille de l'article, ou article/coloris inconnu")
			}
			if err != nil {
				return err
			}
			if _, err := tx.Exec(c, `INSERT INTO article_colors (article_id, color_id) VALUES ($1,$2) ON CONFLICT DO NOTHING`,
				in.ArticleID, cell.ColorID); err != nil {
				return err
			}
			if cell.Quantity == 0 {
				if _, err := tx.Exec(c, `DELETE FROM customer_order_lines WHERE order_id=$1 AND variant_id=$2`, id, variant); err != nil {
					return err
				}
				continue
			}
			if _, err := tx.Exec(c, `INSERT INTO customer_order_lines (order_id, variant_id, quantity, unit_price) VALUES ($1,$2,$3,$4)
				ON CONFLICT (order_id, variant_id) DO UPDATE SET quantity=EXCLUDED.quantity,
				  unit_price=COALESCE(EXCLUDED.unit_price, customer_order_lines.unit_price)`,
				id, variant, cell.Quantity, cell.UnitPrice); err != nil {
				return err
			}
			lines++
		}
		return nil
	})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"lines": lines})
}

// orderRequirements : besoin matière par nomenclature (avec taux de perte) comparé au stock disponible.
func (s *Server) orderRequirements(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		fail(c, err)
		return
	}
	items, err := queryJSON(c, s.DB, `
	WITH need AS (
	  SELECT b.material_id, b.color_id AS bom_color,
	         SUM(l.quantity * b.consumption * (1 + b.waste_rate / 100)) AS qty
	  FROM customer_order_lines l
	  JOIN article_variants v ON v.id = l.variant_id
	  JOIN bom_lines b ON b.article_id = v.article_id
	       AND (b.color_id IS NULL OR b.color_id = v.color_id)
	       AND (b.size_item_id IS NULL OR b.size_item_id = v.size_item_id)
	  WHERE l.order_id = $1
	  GROUP BY b.material_id, b.color_id
	), need_m AS (SELECT material_id, SUM(qty) AS qty FROM need GROUP BY material_id),
	stock AS (
	  SELECT s.material_id, SUM(s.quantity) AS qty FROM v_stock_levels s JOIN warehouses w ON w.id = s.warehouse_id
	  WHERE w.kind IN ('MAGASIN','COUPE','ATELIER') GROUP BY s.material_id
	)
	SELECT jsonb_build_object('material_id', m.id, 'material_code', m.code, 'material_label', m.label, 'unit', m.unit,
	  'required_qty', ROUND(n.qty, 3), 'stock_qty', COALESCE(st.qty, 0),
	  'shortage_qty', GREATEST(ROUND(n.qty - COALESCE(st.qty, 0), 3), 0))
	FROM need_m n JOIN materials m ON m.id = n.material_id LEFT JOIN stock st ON st.material_id = n.material_id
	ORDER BY m.code`, id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": len(items)})
}

func (s *Server) orderProgress(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		fail(c, err)
		return
	}
	items, err := queryJSON(c, s.DB, `SELECT to_jsonb(p) || jsonb_build_object('size_code', sz.size_code, 'color', col.code)
		FROM v_order_progress p JOIN size_grid_items sz ON sz.id = p.size_item_id JOIN colors col ON col.id = p.color_id
		WHERE p.order_id=$1 ORDER BY p.sku`, id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": len(items)})
}

// ---------------------------------------------------------------------
// Coupe
// ---------------------------------------------------------------------

type cuttingOrder struct {
	id, article, color int64
	number, status     string
	order, material    *int64
	marker, allowance  *float64
	plies              *int
}

func loadCutting(c *gin.Context, tx pgx.Tx, id int64) (cuttingOrder, error) {
	var co cuttingOrder
	co.id = id
	err := tx.QueryRow(c, `SELECT number, status, order_id, article_id, color_id, material_id,
			marker_length_m::float8, ply_allowance_m::float8, plies
		FROM cutting_orders WHERE id=$1 FOR UPDATE`, id).
		Scan(&co.number, &co.status, &co.order, &co.article, &co.color, &co.material, &co.marker, &co.allowance, &co.plies)
	return co, err
}

// fillCuttingFromOrder propose les quantités par taille : reste à couper de la commande pour l'article et le coloris.
func (s *Server) fillCuttingFromOrder(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		fail(c, err)
		return
	}
	var n int64
	err = db.WithTx(c, s.DB, userID(c), func(tx pgx.Tx) error {
		co, err := loadCutting(c, tx, id)
		if err != nil {
			return err
		}
		if co.status != "PLANIFIE" {
			return badRequest("Ordre de coupe déjà lancé")
		}
		if co.order == nil {
			return badRequest("Ordre de coupe non rattaché à une commande")
		}
		plies := 0
		if co.plies != nil {
			plies = *co.plies
		}
		tag, err := tx.Exec(c, `
		WITH rest AS (
		  SELECT v.size_item_id, SUM(l.quantity) - COALESCE((
		      SELECT SUM(GREATEST(cs.planned_qty, cs.cut_qty)) FROM cutting_order_sizes cs JOIN cutting_orders o ON o.id = cs.cutting_order_id
		      WHERE o.order_id = $2 AND o.article_id = $3 AND o.color_id = $4 AND o.status <> 'ANNULE' AND o.id <> $1
		        AND cs.size_item_id = v.size_item_id), 0) AS qty
		  FROM customer_order_lines l JOIN article_variants v ON v.id = l.variant_id
		  WHERE l.order_id = $2 AND v.article_id = $3 AND v.color_id = $4
		  GROUP BY v.size_item_id
		)
		INSERT INTO cutting_order_sizes (cutting_order_id, size_item_id, planned_qty, ratio)
		SELECT $1, size_item_id, qty, CASE WHEN $5 > 0 THEN CEIL(qty::numeric / $5)::int ELSE 0 END FROM rest WHERE qty > 0
		ON CONFLICT (cutting_order_id, size_item_id) DO UPDATE SET planned_qty = EXCLUDED.planned_qty, ratio = EXCLUDED.ratio`,
			id, *co.order, co.article, co.color, plies)
		n = tag.RowsAffected()
		return err
	})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"sizes": n})
}

type issueInput struct {
	CoupeWarehouseID int64   `json:"coupe_warehouse_id"`
	RollIDs          []int64 `json:"roll_ids"`
}

// issueRolls sort des rouleaux vers la salle de coupe pour l'ordre (mouvements SORTIE_COUPE).
func issueRolls(c *gin.Context, tx pgx.Tx, co cuttingOrder, in issueInput) (float64, []string, error) {
	var warnings []string
	kind, err := warehouseKind(c, tx, in.CoupeWarehouseID)
	if err != nil {
		return 0, nil, err
	}
	if kind != "COUPE" {
		return 0, nil, badRequest("Le dépôt de destination doit être de type COUPE")
	}
	var seq int64
	if err := tx.QueryRow(c, `SELECT nextval('voucher_seq')`).Scan(&seq); err != nil {
		return 0, nil, err
	}
	voucher := fmt.Sprintf("BSC-%d-%05d", time.Now().Year(), seq)
	total := 0.0
	lots := map[string]bool{}
	if err := lockMaterial(c, tx, *co.material); err != nil {
		return 0, nil, err
	}
	for _, rid := range in.RollIDs {
		var number, status string
		var material int64
		var color, customs, wh *int64
		var remaining *float64
		var dye *string
		err := tx.QueryRow(c, `SELECT roll_number, status, material_id, color_id, customs_file_id, warehouse_id, remaining_m::float8, dye_lot
			FROM fabric_rolls WHERE id=$1 FOR UPDATE`, rid).Scan(&number, &status, &material, &color, &customs, &wh, &remaining, &dye)
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, nil, badRequest(fmt.Sprintf("Rouleau %d inconnu", rid))
		}
		if err != nil {
			return 0, nil, err
		}
		if status != "EN_STOCK" || wh == nil || remaining == nil || *remaining <= 0 {
			return 0, nil, badRequest(fmt.Sprintf("Rouleau %s non disponible (statut %s)", number, status))
		}
		if material != *co.material {
			return 0, nil, badRequest(fmt.Sprintf("Rouleau %s : ce n'est pas le tissu de l'ordre de coupe", number))
		}
		if color != nil && *color != co.color {
			return 0, nil, badRequest(fmt.Sprintf("Rouleau %s : coloris différent de l'ordre de coupe", number))
		}
		if dye != nil {
			lots[*dye] = true
		}
		r := rid
		if _, err := insertMovement(c, tx, userID(c), movement{Kind: "SORTIE_COUPE", MaterialID: material, ColorID: color, RollID: &r,
			CustomsFile: customs, Quantity: *remaining, From: wh, To: &in.CoupeWarehouseID,
			DocumentType: "CUTTING_ORDER", DocumentID: &co.id, Voucher: &voucher}); err != nil {
			return 0, nil, err
		}
		if _, err := tx.Exec(c, `UPDATE fabric_rolls SET warehouse_id=$2, status='EN_COUPE' WHERE id=$1`, rid, in.CoupeWarehouseID); err != nil {
			return 0, nil, err
		}
		if _, err := tx.Exec(c, `INSERT INTO cutting_order_rolls (cutting_order_id, roll_id, issued_m) VALUES ($1,$2,$3)`,
			co.id, rid, round3(*remaining)); err != nil {
			return 0, nil, err
		}
		total += *remaining
	}
	var dyeLots, existing int
	_ = tx.QueryRow(c, `SELECT count(DISTINCT r.dye_lot) FROM cutting_order_rolls cr JOIN fabric_rolls r ON r.id = cr.roll_id
		WHERE cr.cutting_order_id=$1 AND r.dye_lot IS NOT NULL`, co.id).Scan(&dyeLots)
	_ = existing
	if dyeLots > 1 {
		warnings = append(warnings, fmt.Sprintf("Attention : %d bains différents dans ce matelas (risque de nuance)", dyeLots))
	}
	return total, warnings, nil
}

func (s *Server) startCutting(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		fail(c, err)
		return
	}
	var in issueInput
	if err := c.ShouldBindJSON(&in); err != nil || in.CoupeWarehouseID == 0 || len(in.RollIDs) == 0 {
		fail(c, badRequest("coupe_warehouse_id et roll_ids obligatoires"))
		return
	}
	var warnings []string
	var issued, theoretical float64
	err = db.WithTx(c, s.DB, userID(c), func(tx pgx.Tx) error {
		co, err := loadCutting(c, tx, id)
		if err != nil {
			return err
		}
		if co.status != "PLANIFIE" {
			return badRequest("Ordre de coupe déjà lancé")
		}
		if co.material == nil || co.marker == nil || co.plies == nil {
			return badRequest("Renseignez le tissu, la longueur du placement et le nombre de plis avant de lancer la coupe")
		}
		tag, err := tx.Exec(c, `UPDATE cutting_order_sizes SET planned_qty = ratio * $2 WHERE cutting_order_id=$1 AND ratio > 0`, id, *co.plies)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return badRequest("Aucune taille avec un ratio (pièces par pli) : complétez le placement")
		}
		issued, warnings, err = issueRolls(c, tx, co, in)
		if err != nil {
			return err
		}
		allowance := 0.0
		if co.allowance != nil {
			allowance = *co.allowance
		}
		theoretical = round3((*co.marker + allowance) * float64(*co.plies))
		if issued < theoretical {
			warnings = append(warnings, fmt.Sprintf("Métrage sorti %.2f m inférieur au besoin du matelas %.2f m", issued, theoretical))
		}
		if _, err := tx.Exec(c, `UPDATE cutting_orders SET status='EN_COUPE' WHERE id=$1`, id); err != nil {
			return err
		}
		if co.order != nil {
			if _, err := tx.Exec(c, `UPDATE customer_orders SET status='EN_PRODUCTION' WHERE id=$1 AND status='CONFIRMEE'`, *co.order); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		fail(c, err)
		return
	}
	if warnings == nil {
		warnings = []string{}
	}
	c.JSON(http.StatusOK, gin.H{"status": "EN_COUPE", "issued_m": round3(issued), "theoretical_m": theoretical, "warnings": warnings})
}

func (s *Server) addCuttingRolls(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		fail(c, err)
		return
	}
	var in issueInput
	if err := c.ShouldBindJSON(&in); err != nil || in.CoupeWarehouseID == 0 || len(in.RollIDs) == 0 {
		fail(c, badRequest("coupe_warehouse_id et roll_ids obligatoires"))
		return
	}
	var issued float64
	var warnings []string
	err = db.WithTx(c, s.DB, userID(c), func(tx pgx.Tx) error {
		co, err := loadCutting(c, tx, id)
		if err != nil {
			return err
		}
		if co.status != "EN_COUPE" {
			return badRequest("Ordre de coupe non lancé ou déjà terminé")
		}
		issued, warnings, err = issueRolls(c, tx, co, in)
		return err
	})
	if err != nil {
		fail(c, err)
		return
	}
	if warnings == nil {
		warnings = []string{}
	}
	c.JSON(http.StatusOK, gin.H{"issued_m": round3(issued), "warnings": warnings})
}

type completeInput struct {
	Rolls []struct {
		RollID    int64   `json:"roll_id"`
		ReturnedM float64 `json:"returned_m"`
		EndBitM   float64 `json:"end_bit_m"`
	} `json:"rolls"`
	Sizes []struct {
		SizeItemID int64 `json:"size_item_id"`
		CutQty     int   `json:"cut_qty"`
	} `json:"sizes"`
	ReturnWarehouseID *int64 `json:"return_warehouse_id"`
	ChutesWarehouseID *int64 `json:"chutes_warehouse_id"`
	BundleSize        int    `json:"bundle_size"`
}

// completeCutting clôt la coupe : retour des bouts de rouleaux, chutes, consommation réelle,
// quantités coupées par taille et création des paquets (bundles) pour l'atelier.
func (s *Server) completeCutting(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		fail(c, err)
		return
	}
	var in completeInput
	if err := c.ShouldBindJSON(&in); err != nil {
		fail(c, badRequest("Corps JSON invalide"))
		return
	}
	if in.BundleSize < 0 {
		fail(c, badRequest("Taille de paquet invalide"))
		return
	}
	var bundles int
	err = db.WithTx(c, s.DB, userID(c), func(tx pgx.Tx) error {
		if err := internal(c, tx); err != nil {
			return err
		}
		co, err := loadCutting(c, tx, id)
		if err != nil {
			return err
		}
		if co.status != "EN_COUPE" {
			return badRequest("L'ordre de coupe doit être en coupe")
		}
		type rollIn struct{ returned, endBit float64 }
		given := map[int64]rollIn{}
		for _, r := range in.Rolls {
			if r.ReturnedM < 0 || r.EndBitM < 0 {
				return badRequest("Métrages négatifs")
			}
			given[r.RollID] = rollIn{r.ReturnedM, r.EndBitM}
		}
		rows, err := tx.Query(c, `SELECT cr.id, cr.roll_id FROM cutting_order_rolls cr WHERE cr.cutting_order_id=$1 AND cr.consumed_m IS NULL ORDER BY cr.id`, id)
		if err != nil {
			return err
		}
		type link struct{ id, roll int64 }
		var links []link
		for rows.Next() {
			var l link
			if err := rows.Scan(&l.id, &l.roll); err != nil {
				rows.Close()
				return err
			}
			links = append(links, l)
		}
		rows.Close()
		if len(links) == 0 {
			return badRequest("Aucun rouleau en coupe pour cet ordre")
		}
		for rid := range given {
			found := false
			for _, l := range links {
				found = found || l.roll == rid
			}
			if !found {
				return badRequest(fmt.Sprintf("Rouleau %d : n'appartient pas à cet ordre de coupe", rid))
			}
		}
		var retKind string
		if in.ReturnWarehouseID != nil {
			if retKind, err = warehouseKind(c, tx, *in.ReturnWarehouseID); err != nil {
				return err
			}
		}
		if in.ChutesWarehouseID != nil {
			k, err := warehouseKind(c, tx, *in.ChutesWarehouseID)
			if err != nil {
				return err
			}
			if k != "CHUTES" {
				return badRequest("Le dépôt des chutes doit être de type CHUTES")
			}
		}
		if err := lockMaterial(c, tx, *co.material); err != nil {
			return err
		}
		voucher := co.number
		for _, l := range links {
			g := given[l.roll]
			var number string
			var material int64
			var color, customs, wh *int64
			var remaining *float64
			if err := tx.QueryRow(c, `SELECT roll_number, material_id, color_id, customs_file_id, warehouse_id, remaining_m::float8
				FROM fabric_rolls WHERE id=$1 FOR UPDATE`, l.roll).Scan(&number, &material, &color, &customs, &wh, &remaining); err != nil {
				return err
			}
			if remaining == nil || wh == nil {
				return badRequest(fmt.Sprintf("Rouleau %s : état incohérent", number))
			}
			if g.returned+g.endBit > *remaining+0.0005 {
				return badRequest(fmt.Sprintf("Rouleau %s : retour + chute (%.2f) dépassent le métrage en coupe (%.2f)", number, g.returned+g.endBit, *remaining))
			}
			if g.returned > 0 && in.ReturnWarehouseID == nil {
				return badRequest("Dépôt de retour obligatoire pour les bouts de rouleaux rendus")
			}
			if g.endBit > 0 && in.ChutesWarehouseID == nil {
				return badRequest("Dépôt des chutes obligatoire pour déclarer des bouts de rouleau")
			}
			consumed := *remaining - g.returned - g.endBit
			rid := l.roll
			base := movement{MaterialID: material, ColorID: color, RollID: &rid, CustomsFile: customs, From: wh,
				DocumentType: "CUTTING_ORDER", DocumentID: &co.id, Voucher: &voucher}
			if consumed > 0.0005 {
				m := base
				m.Kind, m.Quantity = "CONSOMMATION", consumed
				if _, err := insertMovement(c, tx, userID(c), m); err != nil {
					return err
				}
			}
			if g.endBit > 0 {
				m := base
				m.Kind, m.Quantity, m.To = "CHUTE", g.endBit, in.ChutesWarehouseID
				if _, err := insertMovement(c, tx, userID(c), m); err != nil {
					return err
				}
			}
			newWh, newStatus := wh, "CONSOMME"
			if g.returned > 0 {
				m := base
				m.Kind, m.Quantity, m.To = "RETOUR", g.returned, in.ReturnWarehouseID
				if _, err := insertMovement(c, tx, userID(c), m); err != nil {
					return err
				}
				newWh, newStatus = in.ReturnWarehouseID, rollStatusFor(retKind)
			}
			if _, err := tx.Exec(c, `UPDATE fabric_rolls SET remaining_m=$2, warehouse_id=$3, status=$4 WHERE id=$1`,
				l.roll, round3(g.returned), newWh, newStatus); err != nil {
				return err
			}
			if _, err := tx.Exec(c, `UPDATE cutting_order_rolls SET consumed_m=$2, end_bit_m=$3, returned_m=$4 WHERE id=$1`,
				l.id, round3(consumed), round3(g.endBit), round3(g.returned)); err != nil {
				return err
			}
		}

		// Quantités coupées : saisies, sinon prévues
		for _, sz := range in.Sizes {
			if sz.CutQty < 0 {
				return badRequest("Quantité coupée négative")
			}
			tag, err := tx.Exec(c, `UPDATE cutting_order_sizes SET cut_qty=$3 WHERE cutting_order_id=$1 AND size_item_id=$2`, id, sz.SizeItemID, sz.CutQty)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return badRequest(fmt.Sprintf("Taille %d absente de l'ordre de coupe", sz.SizeItemID))
			}
		}
		if len(in.Sizes) == 0 {
			if _, err := tx.Exec(c, `UPDATE cutting_order_sizes SET cut_qty = planned_qty WHERE cutting_order_id=$1`, id); err != nil {
				return err
			}
		}

		// Paquets
		srows, err := tx.Query(c, `SELECT cs.size_item_id, cs.cut_qty, sz.size_code FROM cutting_order_sizes cs
			JOIN size_grid_items sz ON sz.id = cs.size_item_id WHERE cs.cutting_order_id=$1 AND cs.cut_qty > 0 ORDER BY sz.position, sz.id`, id)
		if err != nil {
			return err
		}
		type sizeCut struct {
			size int64
			qty  int
			code string
		}
		var cuts []sizeCut
		for srows.Next() {
			var sc sizeCut
			if err := srows.Scan(&sc.size, &sc.qty, &sc.code); err != nil {
				srows.Close()
				return err
			}
			cuts = append(cuts, sc)
		}
		srows.Close()
		if len(cuts) == 0 {
			return badRequest("Aucune pièce coupée")
		}
		var next int
		if err := tx.QueryRow(c, `SELECT COALESCE(MAX(bundle_number),0) FROM cut_bundles WHERE cutting_order_id=$1`, id).Scan(&next); err != nil {
			return err
		}
		for _, sc := range cuts {
			var variant int64
			err := tx.QueryRow(c, `
				WITH ins AS (
				  INSERT INTO article_variants (article_id, color_id, size_item_id, sku)
				  SELECT a.id, col.id, s.id, upper(a.code || '-' || col.code || '-' || s.size_code)
				  FROM articles a, colors col, size_grid_items s WHERE a.id=$1 AND col.id=$2 AND s.id=$3
				  ON CONFLICT (article_id, color_id, size_item_id) DO NOTHING RETURNING id)
				SELECT id FROM ins UNION ALL
				SELECT id FROM article_variants WHERE article_id=$1 AND color_id=$2 AND size_item_id=$3 LIMIT 1`,
				co.article, co.color, sc.size).Scan(&variant)
			if err != nil {
				return err
			}
			left := sc.qty
			for left > 0 {
				q := left
				if in.BundleSize > 0 && q > in.BundleSize {
					q = in.BundleSize
				}
				next++
				code := fmt.Sprintf("%s-%03d", co.number, next)
				if _, err := tx.Exec(c, `INSERT INTO cut_bundles (bundle_code, bundle_number, cutting_order_id, variant_id, quantity)
					VALUES ($1,$2,$3,$4,$5)`, code, next, id, variant, q); err != nil {
					return err
				}
				bundles++
				left -= q
			}
		}
		_, err = tx.Exec(c, `UPDATE cutting_orders SET status='COUPE' WHERE id=$1`, id)
		return err
	})
	if err != nil {
		fail(c, err)
		return
	}
	y, err := s.yieldOf(c, id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "COUPE", "bundles": bundles, "yield": y})
}

func (s *Server) yieldOf(c *gin.Context, id int64) (map[string]any, error) {
	var b []byte
	err := s.DB.QueryRow(c, `SELECT to_jsonb(y) || jsonb_build_object(
			'efficiency_pct', CASE WHEN y.consumed_m > 0 THEN ROUND(100 * y.theoretical_m / y.consumed_m, 1) END,
			'consumption_per_piece_m', CASE WHEN y.cut_pieces > 0 THEN ROUND(y.consumed_m / y.cut_pieces, 4) END,
			'end_bit_pct', CASE WHEN y.issued_m > 0 THEN ROUND(100 * y.end_bit_m / y.issued_m, 1) END)
		FROM v_cutting_yield y WHERE y.cutting_order_id=$1`, id).Scan(&b)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound()
	}
	if err != nil {
		return nil, err
	}
	var m map[string]any
	err = json.Unmarshal(b, &m)
	return m, err
}

func (s *Server) cuttingYield(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		fail(c, err)
		return
	}
	y, err := s.yieldOf(c, id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, y)
}

func (s *Server) cuttingBundles(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		fail(c, err)
		return
	}
	items, err := queryJSON(c, s.DB, bundleQuery+` WHERE p.cutting_order_id=$1 ORDER BY p.bundle_code`, id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": len(items)})
}

const bundleQuery = `SELECT to_jsonb(p) || jsonb_build_object('sku', v.sku, 'size_code', sz.size_code, 'color', col.code,
		'article_code', a.code, 'cutting_order', co.number, 'id', p.bundle_id,
		'wip_qty', p.entered_qty - p.ok_qty - p.reject_qty)
	FROM v_bundle_progress p
	JOIN article_variants v ON v.id = p.variant_id
	JOIN articles a ON a.id = v.article_id
	JOIN size_grid_items sz ON sz.id = v.size_item_id
	JOIN colors col ON col.id = v.color_id
	JOIN cutting_orders co ON co.id = p.cutting_order_id`

// ---------------------------------------------------------------------
// Atelier
// ---------------------------------------------------------------------

var stageLabels = map[string]string{
	"ENTREE_CHAINE": "entrée chaîne", "SORTIE_CHAINE": "sortie chaîne", "SORTIE_FINITION": "sortie finition",
	"CONTROLE_OK": "contrôle OK", "RETOUCHE": "retouche", "REBUT": "rebut",
}

// checkBundle vérifie la cohérence du flux d'un paquet : chaque étape ne dépasse pas la précédente.
func checkBundle(c *gin.Context, tx pgx.Tx, bundleID int64) error {
	var code string
	var cut, entered, sewn, finished, ok, rework, reject int
	if err := tx.QueryRow(c, `SELECT bundle_code, cut_qty, entered_qty, sewn_qty, finished_qty, ok_qty, rework_qty, reject_qty
		FROM v_bundle_progress WHERE bundle_id=$1`, bundleID).Scan(&code, &cut, &entered, &sewn, &finished, &ok, &rework, &reject); err != nil {
		return err
	}
	switch {
	case entered > cut:
		return badRequest(fmt.Sprintf("Paquet %s : %d entrées en chaîne pour %d pièces coupées", code, entered, cut))
	case sewn > entered:
		return badRequest(fmt.Sprintf("Paquet %s : sortie chaîne (%d) supérieure aux entrées (%d)", code, sewn, entered))
	case finished > sewn:
		return badRequest(fmt.Sprintf("Paquet %s : sortie finition (%d) supérieure à la sortie chaîne (%d)", code, finished, sewn))
	case ok+reject > finished:
		return badRequest(fmt.Sprintf("Paquet %s : contrôle OK + rebut (%d) supérieurs aux pièces finies (%d)", code, ok+reject, finished))
	}
	return nil
}

func (s *Server) postProductionEvent(c *gin.Context) {
	var in struct {
		Stage         string  `json:"stage"`
		BundleID      *int64  `json:"bundle_id"`
		BundleCode    string  `json:"bundle_code"`
		WorkstationID *int64  `json:"workstation_id"`
		Quantity      *int    `json:"quantity"`
		Notes         *string `json:"notes"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		fail(c, badRequest("Corps JSON invalide"))
		return
	}
	if _, ok := stageLabels[in.Stage]; !ok {
		fail(c, badRequest("Étape inconnue"))
		return
	}
	var out json.RawMessage
	err := db.WithTx(c, s.DB, userID(c), func(tx pgx.Tx) error {
		var bid, co, variant int64
		var qty int
		var coStatus string
		err := tx.QueryRow(c, `SELECT b.id, b.cutting_order_id, b.variant_id, b.quantity, o.status FROM cut_bundles b
			JOIN cutting_orders o ON o.id = b.cutting_order_id
			WHERE b.id = $1 OR b.bundle_code = $2 FOR UPDATE OF b`, in.BundleID, strings.TrimSpace(in.BundleCode)).
			Scan(&bid, &co, &variant, &qty, &coStatus)
		if errors.Is(err, pgx.ErrNoRows) {
			return badRequest("Paquet introuvable : vérifiez le code")
		}
		if err != nil {
			return err
		}
		if coStatus == "ANNULE" {
			return badRequest("Ordre de coupe annulé")
		}
		q := 0
		if in.Quantity != nil {
			q = *in.Quantity
		} else {
			// Sans quantité : tout ce qui est disponible à cette étape
			var cut, entered, sewn, finished, ok, reject int
			if err := tx.QueryRow(c, `SELECT cut_qty, entered_qty, sewn_qty, finished_qty, ok_qty, reject_qty FROM v_bundle_progress WHERE bundle_id=$1`, bid).
				Scan(&cut, &entered, &sewn, &finished, &ok, &reject); err != nil {
				return err
			}
			switch in.Stage {
			case "ENTREE_CHAINE":
				q = cut - entered
			case "SORTIE_CHAINE":
				q = entered - sewn
			case "SORTIE_FINITION":
				q = sewn - finished
			default:
				q = finished - ok - reject
			}
		}
		if q <= 0 {
			return badRequest(fmt.Sprintf("Rien à enregistrer en %s pour ce paquet", stageLabels[in.Stage]))
		}
		var b []byte
		if err := tx.QueryRow(c, `INSERT INTO production_events (stage, bundle_id, cutting_order_id, variant_id, workstation_id, quantity, user_id, notes)
			VALUES ($1,$2,$3,$4,$5,$6,NULLIF($7,0),$8) RETURNING to_jsonb(production_events.*)`,
			in.Stage, bid, co, variant, in.WorkstationID, q, userID(c), in.Notes).Scan(&b); err != nil {
			return err
		}
		out = b
		return checkBundle(c, tx, bid)
	})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, out)
}

func (s *Server) deleteProductionEvent(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		fail(c, err)
		return
	}
	err = db.WithTx(c, s.DB, userID(c), func(tx pgx.Tx) error {
		var bid *int64
		if err := tx.QueryRow(c, `DELETE FROM production_events WHERE id=$1 RETURNING bundle_id`, id).Scan(&bid); err != nil {
			return err
		}
		if bid != nil {
			return checkBundle(c, tx, *bid)
		}
		return nil
	})
	if err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) productionWIP(c *gin.Context) {
	q := bundleQuery + ` WHERE true`
	var args []any
	if v := c.Query("cutting_order_id"); v != "" {
		args = append(args, v)
		q += fmt.Sprintf(" AND p.cutting_order_id::text = $%d", len(args))
	}
	if v := c.Query("order_id"); v != "" {
		args = append(args, v)
		q += fmt.Sprintf(" AND co.order_id::text = $%d", len(args))
	}
	if v := strings.TrimSpace(c.Query("q")); v != "" {
		args = append(args, "%"+v+"%")
		q += fmt.Sprintf(" AND (p.bundle_code ILIKE $%d OR v.sku ILIKE $%d)", len(args), len(args))
	}
	if c.Query("open") == "true" {
		q += " AND p.ok_qty + p.reject_qty < p.cut_qty"
	}
	q += " ORDER BY p.bundle_code LIMIT 2000"
	items, err := queryJSON(c, s.DB, q, args...)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": len(items)})
}

// productionDaily : production du jour par poste et par étape (heure du serveur).
func (s *Server) productionDaily(c *gin.Context) {
	day := c.DefaultQuery("date", time.Now().Format("2006-01-02"))
	if _, err := time.Parse("2006-01-02", day); err != nil {
		fail(c, badRequest("Date au format AAAA-MM-JJ"))
		return
	}
	items, err := queryJSON(c, s.DB, `SELECT jsonb_build_object('workstation', COALESCE(w.code, '—'), 'workstation_label', w.label,
			'stage', e.stage, 'quantity', SUM(e.quantity), 'events', count(*))
		FROM production_events e LEFT JOIN workstations w ON w.id = e.workstation_id
		WHERE e.event_at >= $1::date AND e.event_at < $1::date + 1
		GROUP BY w.code, w.label, e.stage ORDER BY w.code NULLS LAST, e.stage`, day)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"date": day, "items": items, "total": len(items)})
}

// ---------------------------------------------------------------------
// Expéditions
// ---------------------------------------------------------------------

// packShipment ajoute des cartons pleins (et un carton de reste) pour une ligne de commande.
func (s *Server) packShipment(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		fail(c, err)
		return
	}
	var in struct {
		OrderLineID  int64    `json:"order_line_id"`
		Quantity     int      `json:"quantity"`
		PerCarton    int      `json:"per_carton"`
		GrossKg      *float64 `json:"gross_kg"`
		NetKg        *float64 `json:"net_kg"`
		DimensionsCm *string  `json:"dimensions_cm"`
	}
	if err := c.ShouldBindJSON(&in); err != nil || in.OrderLineID == 0 || in.Quantity <= 0 || in.PerCarton <= 0 {
		fail(c, badRequest("order_line_id, quantity et per_carton (positifs) obligatoires"))
		return
	}
	var cartons []int
	err = db.WithTx(c, s.DB, userID(c), func(tx pgx.Tx) error {
		var st string
		var customer int64
		if err := tx.QueryRow(c, `SELECT status, customer_id FROM shipments WHERE id=$1 FOR UPDATE`, id).Scan(&st, &customer); err != nil {
			return err
		}
		if st != "PREPARATION" {
			return badRequest("Expédition validée : colisage non modifiable")
		}
		var variant, oCustomer int64
		var oStatus string
		err := tx.QueryRow(c, `SELECT l.variant_id, o.customer_id, o.status FROM customer_order_lines l JOIN customer_orders o ON o.id = l.order_id
			WHERE l.id=$1`, in.OrderLineID).Scan(&variant, &oCustomer, &oStatus)
		if errors.Is(err, pgx.ErrNoRows) {
			return badRequest("Ligne de commande inconnue")
		}
		if err != nil {
			return err
		}
		if oCustomer != customer {
			return badRequest("La commande n'est pas celle du client de l'expédition")
		}
		if oStatus == "BROUILLON" || oStatus == "ANNULEE" || oStatus == "CLOTUREE" {
			return badRequest("Commande au statut " + oStatus)
		}
		var next int
		if err := tx.QueryRow(c, `SELECT COALESCE(MAX(carton_number),0) FROM shipment_cartons WHERE shipment_id=$1`, id).Scan(&next); err != nil {
			return err
		}
		left := in.Quantity
		for left > 0 {
			q := min(left, in.PerCarton)
			next++
			gross, net := in.GrossKg, in.NetKg
			if q < in.PerCarton {
				// carton incomplet : poids au prorata
				ratio := float64(q) / float64(in.PerCarton)
				if gross != nil {
					g := math.Round(*gross*ratio*1000) / 1000
					gross = &g
				}
				if net != nil {
					n := math.Round(*net*ratio*1000) / 1000
					net = &n
				}
			}
			var carton int64
			if err := tx.QueryRow(c, `INSERT INTO shipment_cartons (shipment_id, carton_number, gross_kg, net_kg, dimensions_cm)
				VALUES ($1,$2,$3,$4,$5) RETURNING id`, id, next, gross, net, in.DimensionsCm).Scan(&carton); err != nil {
				return err
			}
			if _, err := tx.Exec(c, `INSERT INTO shipment_lines (shipment_id, carton_id, order_line_id, variant_id, quantity)
				VALUES ($1,$2,$3,$4,$5)`, id, carton, in.OrderLineID, variant, q); err != nil {
				return err
			}
			cartons = append(cartons, next)
			left -= q
		}
		return nil
	})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"cartons": cartons})
}

// shipmentReady contrôle le colisage et la disponibilité des produits finis (contrôlés OK non encore expédiés).
func (s *Server) shipmentReady(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		fail(c, err)
		return
	}
	var warnings []string
	err = db.WithTx(c, s.DB, userID(c), func(tx pgx.Tx) error {
		var st string
		var customer int64
		if err := tx.QueryRow(c, `SELECT status, customer_id FROM shipments WHERE id=$1 FOR UPDATE`, id).Scan(&st, &customer); err != nil {
			return err
		}
		if st != "PREPARATION" {
			return badRequest("Expédition déjà validée")
		}
		// Sérialise les validations concurrentes
		if _, err := tx.Exec(c, `SELECT pg_advisory_xact_lock(4243, 0)`); err != nil {
			return err
		}
		var n, noCarton, wrongCustomer int
		if err := tx.QueryRow(c, `SELECT count(*), count(*) FILTER (WHERE sl.carton_id IS NULL),
				count(*) FILTER (WHERE sl.order_line_id IS NOT NULL AND o.customer_id <> $2)
			FROM shipment_lines sl LEFT JOIN customer_order_lines l ON l.id = sl.order_line_id LEFT JOIN customer_orders o ON o.id = l.order_id
			WHERE sl.shipment_id=$1`, id, customer).Scan(&n, &noCarton, &wrongCustomer); err != nil {
			return err
		}
		switch {
		case n == 0:
			return badRequest("Expédition vide")
		case noCarton > 0:
			return badRequest(fmt.Sprintf("%d ligne(s) sans carton", noCarton))
		case wrongCustomer > 0:
			return badRequest("Des lignes appartiennent à la commande d'un autre client")
		}
		rows, err := tx.Query(c, `
		WITH here AS (SELECT variant_id, SUM(quantity) AS qty FROM shipment_lines WHERE shipment_id=$1 GROUP BY variant_id),
		ok AS (SELECT variant_id, SUM(ok_qty) AS qty FROM v_bundle_progress GROUP BY variant_id),
		other AS (SELECT sl.variant_id, SUM(sl.quantity) AS qty FROM shipment_lines sl JOIN shipments sh ON sh.id = sl.shipment_id
		          WHERE sh.status IN ('PRETE','EXPEDIEE') AND sh.id <> $1 GROUP BY sl.variant_id)
		SELECT v.sku, h.qty, COALESCE(ok.qty,0) - COALESCE(other.qty,0) AS available
		FROM here h JOIN article_variants v ON v.id = h.variant_id
		LEFT JOIN ok ON ok.variant_id = h.variant_id LEFT JOIN other ON other.variant_id = h.variant_id
		WHERE h.qty > COALESCE(ok.qty,0) - COALESCE(other.qty,0)`, id)
		if err != nil {
			return err
		}
		var short []string
		for rows.Next() {
			var sku string
			var qty, avail int
			if err := rows.Scan(&sku, &qty, &avail); err != nil {
				rows.Close()
				return err
			}
			short = append(short, fmt.Sprintf("%s : %d à expédier, %d contrôlés disponibles", sku, qty, max(avail, 0)))
		}
		rows.Close()
		if len(short) > 0 {
			return badRequest("Produits finis insuffisants — " + strings.Join(short, " ; "))
		}
		over, err := tx.Query(c, `SELECT v.sku, l.quantity, SUM(sl.quantity) + COALESCE((
				SELECT SUM(x.quantity) FROM shipment_lines x JOIN shipments sh ON sh.id = x.shipment_id
				WHERE x.order_line_id = l.id AND sh.status IN ('PRETE','EXPEDIEE') AND sh.id <> $1), 0)
			FROM shipment_lines sl JOIN customer_order_lines l ON l.id = sl.order_line_id JOIN article_variants v ON v.id = l.variant_id
			WHERE sl.shipment_id=$1 GROUP BY v.sku, l.id, l.quantity`, id)
		if err != nil {
			return err
		}
		for over.Next() {
			var sku string
			var ordered, total int
			if err := over.Scan(&sku, &ordered, &total); err != nil {
				over.Close()
				return err
			}
			if total > ordered {
				warnings = append(warnings, fmt.Sprintf("%s : %d expédiés pour %d commandés", sku, total, ordered))
			}
		}
		over.Close()
		_, err = tx.Exec(c, `UPDATE shipments SET status='PRETE' WHERE id=$1`, id)
		return err
	})
	if err != nil {
		fail(c, err)
		return
	}
	if warnings == nil {
		warnings = []string{}
	}
	c.JSON(http.StatusOK, gin.H{"status": "PRETE", "warnings": warnings})
}

// shipShipment passe l'expédition en EXPEDIEE et impute la matière incorporée
// (nomenclature, consommation nette) sur les dossiers douaniers en FIFO.
func (s *Server) shipShipment(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		fail(c, err)
		return
	}
	type imputation struct {
		Material   string  `json:"material"`
		FileNumber *string `json:"file_number"`
		Quantity   float64 `json:"quantity"`
	}
	var imputations []imputation
	var warnings []string
	err = db.WithTx(c, s.DB, userID(c), func(tx pgx.Tx) error {
		var st string
		var decl *string
		if err := tx.QueryRow(c, `SELECT status, export_declaration FROM shipments WHERE id=$1 FOR UPDATE`, id).Scan(&st, &decl); err != nil {
			return err
		}
		if st != "PRETE" {
			return badRequest("L'expédition doit être prête (colisage validé)")
		}
		if decl == nil || strings.TrimSpace(*decl) == "" {
			return badRequest("Saisissez le n° de déclaration d'exportation avant d'expédier")
		}
		if _, err := tx.Exec(c, `SELECT pg_advisory_xact_lock(4244, 0)`); err != nil {
			return err
		}
		rows, err := tx.Query(c, `
			SELECT b.material_id, m.code, SUM(sl.quantity * b.consumption)::float8
			FROM shipment_lines sl JOIN article_variants v ON v.id = sl.variant_id
			JOIN bom_lines b ON b.article_id = v.article_id
			     AND (b.color_id IS NULL OR b.color_id = v.color_id) AND (b.size_item_id IS NULL OR b.size_item_id = v.size_item_id)
			JOIN materials m ON m.id = b.material_id
			WHERE sl.shipment_id=$1 GROUP BY b.material_id, m.code ORDER BY m.code`, id)
		if err != nil {
			return err
		}
		type need struct {
			material int64
			code     string
			qty      float64
		}
		var needs []need
		for rows.Next() {
			var n need
			if err := rows.Scan(&n.material, &n.code, &n.qty); err != nil {
				rows.Close()
				return err
			}
			needs = append(needs, n)
		}
		rows.Close()
		if len(needs) == 0 {
			warnings = append(warnings, "Aucune nomenclature : rien n'est imputé sur les dossiers douaniers")
		}
		for _, n := range needs {
			left := n.qty
			frows, err := tx.Query(c, `SELECT customs_file_id, file_number, remaining_qty::float8 FROM v_customs_clearance
				WHERE material_id=$1 AND remaining_qty > 0 AND status IN ('OUVERT','PARTIEL') AND regime <> 'DROIT_COMMUN'
				ORDER BY (SELECT declaration_date FROM customs_files f WHERE f.id = customs_file_id) NULLS LAST, customs_file_id`, n.material)
			if err != nil {
				return err
			}
			type cap struct {
				id     int64
				number string
				qty    float64
			}
			var caps []cap
			for frows.Next() {
				var cp cap
				if err := frows.Scan(&cp.id, &cp.number, &cp.qty); err != nil {
					frows.Close()
					return err
				}
				caps = append(caps, cp)
			}
			frows.Close()
			for _, cp := range caps {
				if left <= 0.0005 {
					break
				}
				q := round3(math.Min(cp.qty, left))
				if q <= 0 {
					continue
				}
				if _, err := tx.Exec(c, `INSERT INTO export_imputations (shipment_id, customs_file_id, material_id, quantity) VALUES ($1,$2,$3,$4)`,
					id, cp.id, n.material, q); err != nil {
					return err
				}
				num := cp.number
				imputations = append(imputations, imputation{Material: n.code, FileNumber: &num, Quantity: q})
				left -= q
			}
			if left > 0.0005 {
				q := round3(left)
				if _, err := tx.Exec(c, `INSERT INTO export_imputations (shipment_id, material_id, quantity) VALUES ($1,$2,$3)`, id, n.material, q); err != nil {
					return err
				}
				imputations = append(imputations, imputation{Material: n.code, Quantity: q})
				warnings = append(warnings, fmt.Sprintf("%s : %.3f non couvert par un dossier d'admission temporaire ouvert", n.code, q))
			}
		}
		// Statut des dossiers touchés
		if _, err := tx.Exec(c, `UPDATE customs_files f SET status = CASE
				WHEN (SELECT bool_and(remaining_qty <= 0.0005) FROM v_customs_clearance v WHERE v.customs_file_id = f.id) THEN 'APURE'
				ELSE 'PARTIEL' END
			WHERE f.id IN (SELECT customs_file_id FROM export_imputations WHERE shipment_id=$1 AND customs_file_id IS NOT NULL)`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(c, `UPDATE shipments SET status='EXPEDIEE', ship_date=COALESCE(ship_date, current_date) WHERE id=$1`, id); err != nil {
			return err
		}
		// Commandes entièrement expédiées
		_, err = tx.Exec(c, `UPDATE customer_orders o SET status='EXPEDIEE'
			WHERE o.id IN (SELECT l.order_id FROM shipment_lines sl JOIN customer_order_lines l ON l.id = sl.order_line_id WHERE sl.shipment_id=$1)
			  AND o.status IN ('CONFIRMEE','EN_PRODUCTION')
			  AND NOT EXISTS (SELECT 1 FROM v_order_progress p WHERE p.order_id = o.id AND p.shipped_qty < p.ordered_qty)`, id)
		return err
	})
	if err != nil {
		fail(c, err)
		return
	}
	if warnings == nil {
		warnings = []string{}
	}
	if imputations == nil {
		imputations = []imputation{}
	}
	c.JSON(http.StatusOK, gin.H{"status": "EXPEDIEE", "imputations": imputations, "warnings": warnings})
}

// packingList : colisage complet ; ?format=csv pour le transitaire (Excel).
func (s *Server) packingList(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		fail(c, err)
		return
	}
	var head []byte
	err = s.DB.QueryRow(c, `SELECT to_jsonb(sh) || jsonb_build_object('customer', cu.name, 'customer_code', cu.code,
			'cartons', (SELECT count(*) FROM shipment_cartons WHERE shipment_id = sh.id),
			'pieces', (SELECT COALESCE(SUM(quantity),0) FROM shipment_lines WHERE shipment_id = sh.id),
			'gross_kg', (SELECT COALESCE(SUM(gross_kg),0) FROM shipment_cartons WHERE shipment_id = sh.id),
			'net_kg', (SELECT COALESCE(SUM(net_kg),0) FROM shipment_cartons WHERE shipment_id = sh.id))
		FROM shipments sh JOIN customers cu ON cu.id = sh.customer_id WHERE sh.id=$1`, id).Scan(&head)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(c, notFound())
		return
	}
	if err != nil {
		fail(c, err)
		return
	}
	lines, err := queryJSON(c, s.DB, `SELECT jsonb_build_object('carton_number', ct.carton_number, 'gross_kg', ct.gross_kg, 'net_kg', ct.net_kg,
			'dimensions_cm', ct.dimensions_cm, 'order_number', o.number, 'customer_po', o.customer_po, 'article_code', a.code,
			'customer_ref', a.customer_ref, 'color', col.code, 'size_code', sz.size_code, 'sku', v.sku, 'quantity', sl.quantity)
		FROM shipment_lines sl
		LEFT JOIN shipment_cartons ct ON ct.id = sl.carton_id
		LEFT JOIN customer_order_lines l ON l.id = sl.order_line_id LEFT JOIN customer_orders o ON o.id = l.order_id
		JOIN article_variants v ON v.id = sl.variant_id JOIN articles a ON a.id = v.article_id
		JOIN colors col ON col.id = v.color_id JOIN size_grid_items sz ON sz.id = v.size_item_id
		WHERE sl.shipment_id=$1 ORDER BY ct.carton_number NULLS LAST, v.sku`, id)
	if err != nil {
		fail(c, err)
		return
	}
	if c.Query("format") == "csv" {
		var h map[string]any
		_ = json.Unmarshal(head, &h)
		c.Header("Content-Type", "text/csv; charset=utf-8")
		c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="colisage-%v.csv"`, h["number"]))
		c.Writer.Write([]byte("\xEF\xBB\xBF")) // BOM pour Excel
		w := csv.NewWriter(c.Writer)
		w.Comma = ';'
		_ = w.Write([]string{"Carton", "Commande", "PO client", "Article", "Réf. client", "Coloris", "Taille", "SKU", "Quantité", "Brut kg", "Net kg", "Dimensions"})
		for _, raw := range lines {
			var m map[string]any
			_ = json.Unmarshal(raw, &m)
			str := func(k string) string {
				if m[k] == nil {
					return ""
				}
				return strings.ReplaceAll(fmt.Sprint(m[k]), ".", ",")
			}
			txt := func(k string) string {
				if m[k] == nil {
					return ""
				}
				return fmt.Sprint(m[k])
			}
			_ = w.Write([]string{str("carton_number"), txt("order_number"), txt("customer_po"), txt("article_code"), txt("customer_ref"),
				txt("color"), txt("size_code"), txt("sku"), str("quantity"), str("gross_kg"), str("net_kg"), txt("dimensions_cm")})
		}
		w.Flush()
		return
	}
	c.JSON(http.StatusOK, gin.H{"shipment": json.RawMessage(head), "lines": lines})
}
