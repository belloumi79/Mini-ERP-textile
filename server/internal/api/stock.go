package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/belloumi79/Mini-ERP-textile/server/internal/auth"
	"github.com/belloumi79/Mini-ERP-textile/server/internal/db"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

// Rôles autorisés sur les opérations de magasin.
var stockRoles = []string{auth.RoleDirection, auth.RoleMagasinier}
var issueRoles = []string{auth.RoleDirection, auth.RoleMagasinier, auth.RoleChefProduction}

func (s *Server) mountStock(p *gin.RouterGroup) {
	p.POST("/receipts/:id/validate", requireRole(stockRoles...), s.validateReceipt)
	p.POST("/receipts/:id/cancel", requireRole(stockRoles...), s.cancelReceipt)
	p.POST("/stock/vouchers", requireRole(issueRoles...), s.postVoucher)
	p.POST("/inventories/:id/snapshot", requireRole(stockRoles...), s.inventorySnapshot)
	p.POST("/inventories/:id/validate", requireRole(stockRoles...), s.validateInventory)
	p.GET("/stock", s.stockLevels)
	p.GET("/stock/lots", s.stockLots)
	p.GET("/fabric-rolls/:id/history", s.rollHistory)
	p.GET("/customs/clearance", s.customsClearance)
}

// ---------------------------------------------------------------------
// Mouvements
// ---------------------------------------------------------------------

type movement struct {
	Kind         string
	MaterialID   int64
	ColorID      *int64
	RollID       *int64
	CustomsFile  *int64
	Quantity     float64
	From, To     *int64
	DocumentType string
	DocumentID   *int64
	Voucher      *string
	Notes        *string
}

func insertMovement(ctx context.Context, tx pgx.Tx, uid int64, m movement) (json.RawMessage, error) {
	var b []byte
	err := tx.QueryRow(ctx, `INSERT INTO stock_movements
		(kind, material_id, color_id, roll_id, customs_file_id, quantity, from_warehouse_id, to_warehouse_id,
		 document_type, document_id, voucher_number, user_id, notes)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,NULLIF($12,0),$13)
		RETURNING to_jsonb(stock_movements.*)`,
		m.Kind, m.MaterialID, m.ColorID, m.RollID, m.CustomsFile, round3(m.Quantity), m.From, m.To,
		nilIfEmpty(m.DocumentType), m.DocumentID, m.Voucher, uid, m.Notes).Scan(&b)
	return b, err
}

func round3(f float64) float64 { return math.Round(f*1000) / 1000 }

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// lockMaterial sérialise les opérations de stock sur une matière (évite le stock négatif concurrent).
func lockMaterial(ctx context.Context, tx pgx.Tx, materialID int64) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(4242, $1::int)`, materialID)
	return err
}

// rollStatusFor : statut d'un rouleau selon le type du dépôt où il se trouve.
func rollStatusFor(kind string) string {
	switch kind {
	case "COUPE", "ATELIER":
		return "EN_COUPE"
	case "CHUTES":
		return "CONSOMME"
	default:
		return "EN_STOCK"
	}
}

func warehouseKind(ctx context.Context, tx pgx.Tx, id int64) (string, error) {
	var k string
	var active bool
	err := tx.QueryRow(ctx, `SELECT kind, active FROM warehouses WHERE id=$1`, id).Scan(&k, &active)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", badRequest(fmt.Sprintf("Dépôt %d inconnu", id))
	}
	if err == nil && !active {
		return "", badRequest(fmt.Sprintf("Dépôt %d inactif", id))
	}
	return k, err
}

// ---------------------------------------------------------------------
// Bons d'entrée
// ---------------------------------------------------------------------

type receiptWarning struct {
	Line    int64  `json:"receipt_line_id,omitempty"`
	Roll    string `json:"roll_number,omitempty"`
	Message string `json:"message"`
}

// validateReceipt passe le bon en VALIDE et crée les entrées en stock :
// un mouvement par rouleau pour les matières suivies au rouleau, sinon un par ligne.
func (s *Server) validateReceipt(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		fail(c, err)
		return
	}
	var warnings []receiptWarning
	var created int
	err = db.WithTx(c, s.DB, userID(c), func(tx pgx.Tx) error {
		var number, status string
		var warehouseID int64
		var customsID *int64
		err := tx.QueryRow(c, `SELECT number, status, warehouse_id, customs_file_id FROM receipts WHERE id=$1 FOR UPDATE`, id).
			Scan(&number, &status, &warehouseID, &customsID)
		if err != nil {
			return err
		}
		if status != "BROUILLON" {
			return badRequest("Bon déjà " + strings.ToLower(status))
		}
		if _, err := warehouseKind(c, tx, warehouseID); err != nil {
			return err
		}

		type line struct {
			id, material       int64
			color              *int64
			declared, received float64
			matCode, unit      string
			rollTracked        bool
		}
		rows, err := tx.Query(c, `SELECT l.id, l.material_id, l.color_id, l.quantity_declared::float8, l.quantity_received::float8,
				m.code, m.unit, m.roll_tracked
			FROM receipt_lines l JOIN materials m ON m.id = l.material_id WHERE l.receipt_id=$1 ORDER BY l.id`, id)
		if err != nil {
			return err
		}
		var lines []line
		for rows.Next() {
			var l line
			if err := rows.Scan(&l.id, &l.material, &l.color, &l.declared, &l.received, &l.matCode, &l.unit, &l.rollTracked); err != nil {
				rows.Close()
				return err
			}
			lines = append(lines, l)
		}
		rows.Close()
		if len(lines) == 0 {
			return badRequest("Le bon ne contient aucune ligne")
		}

		for _, l := range lines {
			if err := lockMaterial(c, tx, l.material); err != nil {
				return err
			}
			if customsID != nil {
				var inFile bool
				if err := tx.QueryRow(c, `SELECT EXISTS(SELECT 1 FROM customs_file_lines WHERE customs_file_id=$1 AND material_id=$2)`,
					*customsID, l.material).Scan(&inFile); err != nil {
					return err
				}
				if !inFile {
					warnings = append(warnings, receiptWarning{Line: l.id,
						Message: fmt.Sprintf("Matière %s absente des lignes du dossier douanier", l.matCode)})
				}
			}

			type roll struct {
				id                     int64
				number                 string
				material               int64
				color                  *int64
				lenDecl, lenMeas       *float64
				weightDecl, weightMeas *float64
			}
			rr, err := tx.Query(c, `SELECT id, roll_number, material_id, color_id,
					length_declared_m::float8, length_measured_m::float8, weight_declared_kg::float8, weight_measured_kg::float8
				FROM fabric_rolls WHERE receipt_line_id=$1 ORDER BY id FOR UPDATE`, l.id)
			if err != nil {
				return err
			}
			var rolls []roll
			for rr.Next() {
				var r roll
				if err := rr.Scan(&r.id, &r.number, &r.material, &r.color, &r.lenDecl, &r.lenMeas, &r.weightDecl, &r.weightMeas); err != nil {
					rr.Close()
					return err
				}
				rolls = append(rolls, r)
			}
			rr.Close()

			if l.rollTracked && len(rolls) == 0 {
				return badRequest(fmt.Sprintf("Ligne %s : matière suivie au rouleau, saisissez les rouleaux avant de valider", l.matCode))
			}
			if len(rolls) == 0 {
				if l.received <= 0 {
					warnings = append(warnings, receiptWarning{Line: l.id, Message: fmt.Sprintf("Ligne %s : quantité reçue nulle, aucune entrée", l.matCode)})
					continue
				}
				if _, err := insertMovement(c, tx, userID(c), movement{Kind: "ENTREE", MaterialID: l.material, ColorID: l.color,
					CustomsFile: customsID, Quantity: l.received, To: &warehouseID,
					DocumentType: "RECEIPT", DocumentID: &id, Voucher: &number}); err != nil {
					return err
				}
				created++
				if l.declared > 0 && math.Abs(l.received-l.declared)/l.declared > 0.02 {
					warnings = append(warnings, receiptWarning{Line: l.id, Message: fmt.Sprintf(
						"Ligne %s : reçu %.3f pour %.3f déclaré (%+.1f %%)", l.matCode, l.received, l.declared, 100*(l.received-l.declared)/l.declared)})
				}
				continue
			}

			byWeight := l.unit == "KG"
			total := 0.0
			for _, r := range rolls {
				if r.material != l.material {
					return badRequest(fmt.Sprintf("Rouleau %s : matière différente de la ligne", r.number))
				}
				color := r.color
				if color == nil {
					color = l.color
				}
				if l.color != nil && color != nil && *color != *l.color {
					return badRequest(fmt.Sprintf("Rouleau %s : coloris différent de la ligne", r.number))
				}
				decl, meas := r.lenDecl, r.lenMeas
				if byWeight {
					decl, meas = r.weightDecl, r.weightMeas
				}
				var q float64
				switch {
				case meas != nil && *meas > 0:
					q = *meas
				case decl != nil && *decl > 0:
					q = *decl
					warnings = append(warnings, receiptWarning{Roll: r.number, Message: "Non mesuré : quantité déclarée retenue"})
				default:
					return badRequest(fmt.Sprintf("Rouleau %s : aucune quantité (déclarée ou mesurée)", r.number))
				}
				if decl != nil && meas != nil && *decl > 0 && math.Abs(*meas-*decl)/(*decl) > 0.01 {
					warnings = append(warnings, receiptWarning{Roll: r.number, Message: fmt.Sprintf(
						"Écart mesuré/déclaré : %.2f pour %.2f (%+.1f %%)", *meas, *decl, 100*(*meas-*decl)/(*decl))})
				}
				if _, err := tx.Exec(c, `UPDATE fabric_rolls SET color_id=$2, customs_file_id=$3, warehouse_id=$4,
						remaining_m=$5, status='EN_STOCK' WHERE id=$1`, r.id, color, customsID, warehouseID, q); err != nil {
					return err
				}
				rid := r.id
				if _, err := insertMovement(c, tx, userID(c), movement{Kind: "ENTREE", MaterialID: l.material, ColorID: color,
					RollID: &rid, CustomsFile: customsID, Quantity: q, To: &warehouseID,
					DocumentType: "RECEIPT", DocumentID: &id, Voucher: &number}); err != nil {
					return err
				}
				created++
				total += q
			}
			if _, err := tx.Exec(c, `UPDATE receipt_lines SET quantity_received=$2 WHERE id=$1`, l.id, round3(total)); err != nil {
				return err
			}
			if l.declared > 0 && math.Abs(total-l.declared)/l.declared > 0.02 {
				warnings = append(warnings, receiptWarning{Line: l.id, Message: fmt.Sprintf(
					"Ligne %s : %d rouleau(x) = %.2f pour %.2f déclaré", l.matCode, len(rolls), total, l.declared)})
			}
		}
		_, err = tx.Exec(c, `UPDATE receipts SET status='VALIDE' WHERE id=$1`, id)
		return err
	})
	if err != nil {
		fail(c, err)
		return
	}
	if warnings == nil {
		warnings = []receiptWarning{}
	}
	c.JSON(http.StatusOK, gin.H{"status": "VALIDE", "movements": created, "warnings": warnings})
}

func (s *Server) cancelReceipt(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		fail(c, err)
		return
	}
	err = db.WithTx(c, s.DB, userID(c), func(tx pgx.Tx) error {
		tag, err := tx.Exec(c, `UPDATE receipts SET status='ANNULE' WHERE id=$1 AND status='BROUILLON'`, id)
		if err == nil && tag.RowsAffected() == 0 {
			return badRequest("Seul un bon en brouillon peut être annulé ; corrigez un bon validé par une sortie ou un inventaire")
		}
		return err
	})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ANNULE"})
}

// ---------------------------------------------------------------------
// Bons de sortie, retours, transferts, chutes
// ---------------------------------------------------------------------

type voucherLine struct {
	MaterialID    *int64   `json:"material_id"`
	ColorID       *int64   `json:"color_id"`
	RollID        *int64   `json:"roll_id"`
	CustomsFileID *int64   `json:"customs_file_id"`
	Quantity      *float64 `json:"quantity"`
}

type voucherInput struct {
	Kind            string        `json:"kind"`
	FromWarehouseID *int64        `json:"from_warehouse_id"`
	ToWarehouseID   *int64        `json:"to_warehouse_id"`
	DocumentType    string        `json:"document_type"`
	DocumentID      *int64        `json:"document_id"`
	Notes           *string       `json:"notes"`
	Lines           []voucherLine `json:"lines"`
}

var voucherPrefix = map[string]string{
	"SORTIE_COUPE": "BSC", "SORTIE_ATELIER": "BSA", "TRANSFERT": "BT", "RETOUR": "BR", "CHUTE": "BCH", "CONSOMMATION": "BCO",
}

// postVoucher enregistre un bon multi-lignes en une seule transaction.
//   - rouleau : il se déplace entier ; pour un RETOUR, quantity = métrage rendu,
//     la différence est enregistrée en CONSOMMATION.
//   - autre matière : sans dossier douanier précisé, prélèvement FIFO par date de déclaration.
func (s *Server) postVoucher(c *gin.Context) {
	var in voucherInput
	if err := c.ShouldBindJSON(&in); err != nil {
		fail(c, badRequest("Corps JSON invalide"))
		return
	}
	prefix, ok := voucherPrefix[in.Kind]
	if !ok {
		fail(c, badRequest("Type de bon inconnu : SORTIE_COUPE, SORTIE_ATELIER, TRANSFERT, RETOUR, CHUTE ou CONSOMMATION"))
		return
	}
	if in.FromWarehouseID == nil {
		fail(c, badRequest("Dépôt de départ obligatoire"))
		return
	}
	if in.Kind == "CONSOMMATION" {
		in.ToWarehouseID = nil
	} else if in.ToWarehouseID == nil || *in.ToWarehouseID == *in.FromWarehouseID {
		fail(c, badRequest("Dépôt de destination obligatoire et différent du départ"))
		return
	}
	if len(in.Lines) == 0 {
		fail(c, badRequest("Aucune ligne"))
		return
	}

	var voucher string
	var out []json.RawMessage
	err := db.WithTx(c, s.DB, userID(c), func(tx pgx.Tx) error {
		if _, err := warehouseKind(c, tx, *in.FromWarehouseID); err != nil {
			return err
		}
		toKind := ""
		if in.ToWarehouseID != nil {
			k, err := warehouseKind(c, tx, *in.ToWarehouseID)
			if err != nil {
				return err
			}
			toKind = k
		}
		if in.Kind == "CHUTE" && toKind != "CHUTES" {
			return badRequest("Un bon de chute doit aller vers un dépôt de type CHUTES")
		}
		var seq int64
		if err := tx.QueryRow(c, `SELECT nextval('voucher_seq')`).Scan(&seq); err != nil {
			return err
		}
		voucher = fmt.Sprintf("%s-%d-%05d", prefix, time.Now().Year(), seq)

		base := movement{Kind: in.Kind, From: in.FromWarehouseID, To: in.ToWarehouseID,
			DocumentType: in.DocumentType, DocumentID: in.DocumentID, Voucher: &voucher, Notes: in.Notes}

		for i, l := range in.Lines {
			n := i + 1
			if l.RollID != nil {
				ms, err := s.moveRoll(c, tx, in, base, toKind, l, n)
				if err != nil {
					return err
				}
				out = append(out, ms...)
				continue
			}
			if l.MaterialID == nil || l.Quantity == nil || *l.Quantity <= 0 {
				return badRequest(fmt.Sprintf("Ligne %d : matière et quantité positive obligatoires", n))
			}
			var code string
			var rollTracked bool
			if err := tx.QueryRow(c, `SELECT code, roll_tracked FROM materials WHERE id=$1`, *l.MaterialID).Scan(&code, &rollTracked); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return badRequest(fmt.Sprintf("Ligne %d : matière inconnue", n))
				}
				return err
			}
			if rollTracked {
				return badRequest(fmt.Sprintf("Ligne %d : %s est suivie au rouleau, indiquez le rouleau", n, code))
			}
			if err := lockMaterial(c, tx, *l.MaterialID); err != nil {
				return err
			}
			allocs, err := allocate(c, tx, *in.FromWarehouseID, *l.MaterialID, l.ColorID, l.CustomsFileID, *l.Quantity)
			if err != nil {
				var short *shortage
				if errors.As(err, &short) {
					return badRequest(fmt.Sprintf("Ligne %d : stock insuffisant pour %s (disponible %.3f, demandé %.3f)",
						n, code, short.available, *l.Quantity))
				}
				return err
			}
			for _, a := range allocs {
				m := base
				m.MaterialID, m.ColorID, m.CustomsFile, m.Quantity = *l.MaterialID, l.ColorID, a.customsFile, a.qty
				b, err := insertMovement(c, tx, userID(c), m)
				if err != nil {
					return err
				}
				out = append(out, b)
			}
		}
		return nil
	})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"voucher_number": voucher, "movements": out})
}

func (s *Server) moveRoll(c *gin.Context, tx pgx.Tx, in voucherInput, base movement, toKind string, l voucherLine, n int) ([]json.RawMessage, error) {
	var number, status string
	var material int64
	var color, customs, wh *int64
	var remaining *float64
	err := tx.QueryRow(c, `SELECT roll_number, material_id, color_id, customs_file_id, warehouse_id, remaining_m::float8, status
		FROM fabric_rolls WHERE id=$1 FOR UPDATE`, *l.RollID).Scan(&number, &material, &color, &customs, &wh, &remaining, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, badRequest(fmt.Sprintf("Ligne %d : rouleau inconnu", n))
	}
	if err != nil {
		return nil, err
	}
	if wh == nil || *wh != *in.FromWarehouseID || remaining == nil || status == "CONSOMME" {
		return nil, badRequest(fmt.Sprintf("Ligne %d : le rouleau %s n'est pas disponible dans le dépôt de départ", n, number))
	}
	if l.MaterialID != nil && *l.MaterialID != material {
		return nil, badRequest(fmt.Sprintf("Ligne %d : le rouleau %s n'est pas de cette matière", n, number))
	}
	if err := lockMaterial(c, tx, material); err != nil {
		return nil, err
	}
	rid := *l.RollID
	m := base
	m.MaterialID, m.ColorID, m.RollID, m.CustomsFile = material, color, &rid, customs

	var out []json.RawMessage
	add := func(mv movement) error {
		if mv.Quantity <= 0 {
			return nil
		}
		b, err := insertMovement(c, tx, userID(c), mv)
		if err == nil {
			out = append(out, b)
		}
		return err
	}

	switch in.Kind {
	case "RETOUR":
		if l.Quantity == nil || *l.Quantity < 0 || *l.Quantity > *remaining+0.0005 {
			return nil, badRequest(fmt.Sprintf("Ligne %d : métrage rendu du rouleau %s entre 0 et %.2f", n, number, *remaining))
		}
		back := *l.Quantity
		m.Quantity = back
		if err := add(m); err != nil {
			return nil, err
		}
		used := m
		used.Kind, used.To, used.Quantity = "CONSOMMATION", nil, *remaining-back
		if err := add(used); err != nil {
			return nil, err
		}
		newWh, newStatus := in.ToWarehouseID, rollStatusFor(toKind)
		if back <= 0.0005 {
			newWh, newStatus = wh, "CONSOMME"
		}
		_, err = tx.Exec(c, `UPDATE fabric_rolls SET remaining_m=$2, warehouse_id=$3, status=$4 WHERE id=$1`,
			rid, round3(back), newWh, newStatus)
	case "CONSOMMATION":
		q := *remaining
		if l.Quantity != nil {
			q = *l.Quantity
		}
		if q <= 0 || q > *remaining+0.0005 {
			return nil, badRequest(fmt.Sprintf("Ligne %d : consommation du rouleau %s entre 0 et %.2f", n, number, *remaining))
		}
		m.Quantity = q
		if err := add(m); err != nil {
			return nil, err
		}
		left := *remaining - q
		st := status
		if left <= 0.0005 {
			st = "CONSOMME"
		}
		_, err = tx.Exec(c, `UPDATE fabric_rolls SET remaining_m=$2, status=$3 WHERE id=$1`, rid, round3(left), st)
	default:
		if l.Quantity != nil && math.Abs(*l.Quantity-*remaining) > 0.0005 {
			return nil, badRequest(fmt.Sprintf("Ligne %d : un rouleau se déplace entier (%s : %.2f restant)", n, number, *remaining))
		}
		m.Quantity = *remaining
		if err := add(m); err != nil {
			return nil, err
		}
		_, err = tx.Exec(c, `UPDATE fabric_rolls SET warehouse_id=$2, status=$3 WHERE id=$1`, rid, *in.ToWarehouseID, rollStatusFor(toKind))
	}
	return out, err
}

type allocation struct {
	customsFile *int64
	qty         float64
}

type shortage struct{ available float64 }

func (s *shortage) Error() string { return "stock insuffisant" }

// allocate répartit une quantité sur les lots disponibles d'un dépôt.
// Lot imposé si customsFile est fourni ; sinon FIFO par date de déclaration (lots sans dossier en dernier).
func allocate(ctx context.Context, tx pgx.Tx, warehouse, material int64, color, customsFile *int64, qty float64) ([]allocation, error) {
	sql := `SELECT l.customs_file_id, l.quantity::float8
		FROM v_stock_lots l LEFT JOIN customs_files f ON f.id = l.customs_file_id
		WHERE l.warehouse_id=$1 AND l.material_id=$2 AND l.color_id IS NOT DISTINCT FROM $3 AND l.quantity > 0`
	args := []any{warehouse, material, color}
	if customsFile != nil {
		sql += ` AND l.customs_file_id = $4`
		args = append(args, *customsFile)
	}
	sql += ` ORDER BY f.declaration_date NULLS LAST, f.id NULLS LAST`
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []allocation
	left, available := qty, 0.0
	for rows.Next() {
		var a allocation
		var q float64
		if err := rows.Scan(&a.customsFile, &q); err != nil {
			return nil, err
		}
		available += q
		if left <= 0.0005 {
			continue
		}
		take := math.Min(q, left)
		a.qty = round3(take)
		left -= take
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if left > 0.0005 {
		return nil, &shortage{available: available}
	}
	return out, nil
}

// ---------------------------------------------------------------------
// Inventaires
// ---------------------------------------------------------------------

// inventorySnapshot remplit l'inventaire avec le stock théorique du dépôt :
// une ligne par rouleau présent, une ligne par lot (matière × coloris × dossier) pour le reste.
func (s *Server) inventorySnapshot(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		fail(c, err)
		return
	}
	var n int64
	err = db.WithTx(c, s.DB, userID(c), func(tx pgx.Tx) error {
		var status string
		var wh int64
		if err := tx.QueryRow(c, `SELECT status, warehouse_id FROM inventories WHERE id=$1 FOR UPDATE`, id).Scan(&status, &wh); err != nil {
			return err
		}
		if status != "EN_COURS" {
			return badRequest("Inventaire clôturé")
		}
		var existing bool
		if err := tx.QueryRow(c, `SELECT EXISTS(SELECT 1 FROM inventory_lines WHERE inventory_id=$1)`, id).Scan(&existing); err != nil {
			return err
		}
		if existing {
			return &apiError{http.StatusConflict, "deja_initialise", "L'inventaire contient déjà des lignes"}
		}
		t1, err := tx.Exec(c, `INSERT INTO inventory_lines (inventory_id, material_id, color_id, roll_id, customs_file_id, theoretical_qty)
			SELECT $1, r.material_id, r.color_id, r.id, r.customs_file_id, r.remaining_m
			FROM fabric_rolls r WHERE r.warehouse_id=$2 AND r.status <> 'CONSOMME' AND r.remaining_m > 0
			ORDER BY r.material_id, r.roll_number`, id, wh)
		if err != nil {
			return err
		}
		t2, err := tx.Exec(c, `INSERT INTO inventory_lines (inventory_id, material_id, color_id, customs_file_id, theoretical_qty)
			SELECT $1, l.material_id, l.color_id, l.customs_file_id, l.quantity
			FROM v_stock_lots l JOIN materials m ON m.id = l.material_id
			WHERE l.warehouse_id=$2 AND NOT m.roll_tracked AND l.quantity <> 0
			ORDER BY m.code`, id, wh)
		n = t1.RowsAffected() + t2.RowsAffected()
		return err
	})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"lines": n})
}

// validateInventory compare chaque quantité comptée au stock actuel et passe les écarts
// en AJUSTEMENT_INVENTAIRE. Toutes les lignes doivent être comptées.
func (s *Server) validateInventory(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		fail(c, err)
		return
	}
	type adj struct {
		LineID   int64   `json:"inventory_line_id"`
		Material string  `json:"material"`
		Roll     *string `json:"roll_number"`
		Before   float64 `json:"theoretical"`
		Counted  float64 `json:"counted"`
		Diff     float64 `json:"difference"`
	}
	adjustments := []adj{}
	err = db.WithTx(c, s.DB, userID(c), func(tx pgx.Tx) error {
		var status, number string
		var wh int64
		if err := tx.QueryRow(c, `SELECT status, number, warehouse_id FROM inventories WHERE id=$1 FOR UPDATE`, id).
			Scan(&status, &number, &wh); err != nil {
			return err
		}
		if status != "EN_COURS" {
			return badRequest("Inventaire déjà clôturé")
		}
		var missing int
		if err := tx.QueryRow(c, `SELECT count(*) FROM inventory_lines WHERE inventory_id=$1 AND counted_qty IS NULL`, id).Scan(&missing); err != nil {
			return err
		}
		if missing > 0 {
			return badRequest(fmt.Sprintf("%d ligne(s) non comptée(s) : saisissez 0 pour un article absent", missing))
		}
		type line struct {
			id, material        int64
			color, roll, cfile  *int64
			counted             float64
			code                string
		}
		rows, err := tx.Query(c, `SELECT l.id, l.material_id, l.color_id, l.roll_id, l.customs_file_id, l.counted_qty::float8, m.code
			FROM inventory_lines l JOIN materials m ON m.id = l.material_id WHERE l.inventory_id=$1 ORDER BY l.id`, id)
		if err != nil {
			return err
		}
		var lines []line
		for rows.Next() {
			var l line
			if err := rows.Scan(&l.id, &l.material, &l.color, &l.roll, &l.cfile, &l.counted, &l.code); err != nil {
				rows.Close()
				return err
			}
			lines = append(lines, l)
		}
		rows.Close()
		if len(lines) == 0 {
			return badRequest("Inventaire vide : lancez l'initialisation ou ajoutez des lignes")
		}
		var whKind string
		if err := tx.QueryRow(c, `SELECT kind FROM warehouses WHERE id=$1`, wh).Scan(&whKind); err != nil {
			return err
		}

		for _, l := range lines {
			if err := lockMaterial(c, tx, l.material); err != nil {
				return err
			}
			var current float64
			var rollNumber *string
			if l.roll != nil {
				var rn string
				var rwh *int64
				var rem *float64
				var rst string
				if err := tx.QueryRow(c, `SELECT roll_number, warehouse_id, remaining_m::float8, status FROM fabric_rolls WHERE id=$1 FOR UPDATE`, *l.roll).
					Scan(&rn, &rwh, &rem, &rst); err != nil {
					return err
				}
				rollNumber = &rn
				if rwh == nil || *rwh != wh || rst == "CONSOMME" {
					if l.counted > 0 {
						return badRequest(fmt.Sprintf("Rouleau %s enregistré dans un autre dépôt : faites d'abord un transfert", rn))
					}
					continue
				}
				if rem != nil {
					current = *rem
				}
				l.cfile = nil // le lot du rouleau fait foi
				if err := tx.QueryRow(c, `SELECT customs_file_id FROM fabric_rolls WHERE id=$1`, *l.roll).Scan(&l.cfile); err != nil {
					return err
				}
			} else {
				err := tx.QueryRow(c, `SELECT COALESCE(SUM(quantity),0)::float8 FROM v_stock_lots
					WHERE warehouse_id=$1 AND material_id=$2 AND color_id IS NOT DISTINCT FROM $3 AND customs_file_id IS NOT DISTINCT FROM $4`,
					wh, l.material, l.color, l.cfile).Scan(&current)
				if err != nil {
					return err
				}
			}
			diff := round3(l.counted - current)
			if _, err := tx.Exec(c, `UPDATE inventory_lines SET theoretical_qty=$2 WHERE id=$1`, l.id, round3(current)); err != nil {
				return err
			}
			if math.Abs(diff) < 0.0005 {
				continue
			}
			m := movement{Kind: "AJUSTEMENT_INVENTAIRE", MaterialID: l.material, ColorID: l.color, RollID: l.roll,
				CustomsFile: l.cfile, Quantity: math.Abs(diff), DocumentType: "INVENTORY", DocumentID: &id, Voucher: &number}
			whID := wh
			if diff > 0 {
				m.To = &whID
			} else {
				m.From = &whID
			}
			if _, err := insertMovement(c, tx, userID(c), m); err != nil {
				return err
			}
			if l.roll != nil {
				st := rollStatusFor(whKind)
				if l.counted <= 0.0005 {
					st = "CONSOMME"
				}
				if _, err := tx.Exec(c, `UPDATE fabric_rolls SET remaining_m=$2, status=$3 WHERE id=$1`, *l.roll, round3(l.counted), st); err != nil {
					return err
				}
			}
			adjustments = append(adjustments, adj{LineID: l.id, Material: l.code, Roll: rollNumber, Before: round3(current), Counted: l.counted, Diff: diff})
		}
		_, err = tx.Exec(c, `UPDATE inventories SET status='VALIDE' WHERE id=$1`, id)
		return err
	})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "VALIDE", "adjustments": adjustments})
}

// ---------------------------------------------------------------------
// Consultations
// ---------------------------------------------------------------------

func (s *Server) stockQuery(c *gin.Context, lots bool) {
	view, lotCols, lotJoin := "v_stock_levels", "", ""
	if lots {
		view = "v_stock_lots"
		lotCols = `, 'customs_file_id', s.customs_file_id, 'file_number', f.file_number, 'dum_number', f.dum_number`
		lotJoin = ` LEFT JOIN customs_files f ON f.id = s.customs_file_id`
	}
	q := `SELECT jsonb_build_object('warehouse_id', s.warehouse_id, 'warehouse', w.code,
	        'material_id', s.material_id, 'material_code', m.code, 'material_label', m.label, 'category', m.category,
	        'unit', m.unit, 'color_id', s.color_id, 'color', col.code, 'quantity', s.quantity` + lotCols + `,
	        'rolls', (SELECT count(*) FROM fabric_rolls r WHERE r.warehouse_id = s.warehouse_id AND r.material_id = s.material_id
	                   AND r.color_id IS NOT DISTINCT FROM s.color_id AND r.status <> 'CONSOMME' AND r.remaining_m > 0))
	      FROM ` + view + ` s JOIN materials m ON m.id = s.material_id JOIN warehouses w ON w.id = s.warehouse_id
	      LEFT JOIN colors col ON col.id = s.color_id` + lotJoin + ` WHERE s.quantity <> 0`
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		q += " AND " + strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(args)))
	}
	for _, f := range []string{"warehouse_id", "material_id", "color_id"} {
		if v := c.Query(f); v != "" {
			add("s."+f+"::text = ?", v)
		}
	}
	if lots {
		if v := c.Query("customs_file_id"); v != "" {
			add("s.customs_file_id::text = ?", v)
		}
	}
	if v := c.Query("category"); v != "" {
		add("m.category = ?", v)
	}
	if v := strings.TrimSpace(c.Query("q")); v != "" {
		add("(m.code ILIKE ? OR m.label ILIKE ?)", "%"+v+"%")
	}
	q += " ORDER BY m.code, w.code, col.code NULLS FIRST"
	items, err := queryJSON(c, s.DB, q, args...)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": len(items)})
}

func (s *Server) stockLevels(c *gin.Context) { s.stockQuery(c, false) }
func (s *Server) stockLots(c *gin.Context)   { s.stockQuery(c, true) }

func (s *Server) rollHistory(c *gin.Context) {
	id, err := parseID(c)
	if err != nil {
		fail(c, err)
		return
	}
	items, err := queryJSON(c, s.DB, `SELECT jsonb_build_object('id', m.id, 'movement_date', m.movement_date, 'kind', m.kind,
			'quantity', m.quantity, 'from', wf.code, 'to', wt.code, 'voucher_number', m.voucher_number,
			'username', u.username, 'notes', m.notes)
		FROM stock_movements m
		LEFT JOIN warehouses wf ON wf.id = m.from_warehouse_id
		LEFT JOIN warehouses wt ON wt.id = m.to_warehouse_id
		LEFT JOIN users u ON u.id = m.user_id
		WHERE m.roll_id=$1 ORDER BY m.id`, id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": len(items)})
}

func (s *Server) customsClearance(c *gin.Context) {
	q := `SELECT to_jsonb(v) FROM v_customs_clearance v WHERE true`
	var args []any
	if v := c.Query("customs_file_id"); v != "" {
		args = append(args, v)
		q += " AND v.customs_file_id::text = $1"
	}
	if c.Query("open") == "true" {
		q += " AND v.status IN ('OUVERT','PARTIEL')"
	}
	q += " ORDER BY v.clearance_deadline NULLS LAST, v.file_number, v.material_code"
	items, err := queryJSON(c, s.DB, q, args...)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": len(items)})
}
