-- =====================================================================
-- Phase 3 : commandes, coupe, atelier, expéditions, apurement par nomenclature
-- =====================================================================

-- Matelas : surlongueur par pli (bouts de table) prise en compte dans le besoin théorique
ALTER TABLE cutting_orders ADD COLUMN ply_allowance_m NUMERIC(6,3) NOT NULL DEFAULT 0 CHECK (ply_allowance_m >= 0);
ALTER TABLE cut_bundles ADD COLUMN bundle_number INT;
CREATE INDEX IF NOT EXISTS cut_bundles_co_idx ON cut_bundles (cutting_order_id);
CREATE INDEX IF NOT EXISTS production_events_bundle_idx ON production_events (bundle_id);
CREATE INDEX IF NOT EXISTS shipment_lines_shipment_idx ON shipment_lines (shipment_id);
CREATE INDEX IF NOT EXISTS customer_order_lines_order_idx ON customer_order_lines (order_id);

-- Imputation des exportations sur les dossiers d'admission temporaire :
-- quantité de matière incorporée (nomenclature × pièces exportées), répartie en FIFO.
CREATE TABLE export_imputations (
  id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  shipment_id      BIGINT NOT NULL REFERENCES shipments(id),
  customs_file_id  BIGINT REFERENCES customs_files(id),   -- NULL = non couvert par un dossier
  material_id      BIGINT NOT NULL REFERENCES materials(id),
  quantity         NUMERIC(14,3) NOT NULL CHECK (quantity > 0),
  created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX export_imputations_file_idx ON export_imputations (customs_file_id, material_id);
CREATE TRIGGER export_imputations_audit AFTER INSERT OR UPDATE OR DELETE ON export_imputations
  FOR EACH ROW EXECUTE FUNCTION trg_audit();
CREATE TRIGGER export_imputations_readonly BEFORE UPDATE OR DELETE ON export_imputations
  FOR EACH ROW EXECUTE FUNCTION trg_movement_readonly();

-- ---------------------------------------------------------------------
-- Verrous
-- ---------------------------------------------------------------------
CREATE OR REPLACE FUNCTION trg_order_line_lock() RETURNS trigger AS $$
DECLARE st TEXT;
BEGIN
  SELECT status INTO st FROM customer_orders WHERE id = COALESCE(NEW.order_id, OLD.order_id);
  IF st IS NOT NULL AND st <> 'BROUILLON' THEN
    RAISE EXCEPTION 'Commande confirmée : lignes non modifiables (repasser en brouillon)' USING ERRCODE = 'check_violation';
  END IF;
  IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;
CREATE TRIGGER customer_order_lines_lock BEFORE INSERT OR UPDATE OR DELETE ON customer_order_lines
  FOR EACH ROW EXECUTE FUNCTION trg_order_line_lock();

CREATE OR REPLACE FUNCTION trg_cutting_size_lock() RETURNS trigger AS $$
DECLARE st TEXT;
BEGIN
  SELECT status INTO st FROM cutting_orders WHERE id = COALESCE(NEW.cutting_order_id, OLD.cutting_order_id);
  IF st IS NOT NULL AND st <> 'PLANIFIE' AND current_setting('app.internal', true) IS DISTINCT FROM 'on' THEN
    RAISE EXCEPTION 'Ordre de coupe lancé : tailles non modifiables' USING ERRCODE = 'check_violation';
  END IF;
  IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;
CREATE TRIGGER cutting_order_sizes_lock BEFORE INSERT OR UPDATE OR DELETE ON cutting_order_sizes
  FOR EACH ROW EXECUTE FUNCTION trg_cutting_size_lock();

CREATE OR REPLACE FUNCTION trg_cutting_order_lock() RETURNS trigger AS $$
BEGIN
  IF TG_OP = 'DELETE' THEN
    IF OLD.status <> 'PLANIFIE' THEN
      RAISE EXCEPTION 'Ordre de coupe % lancé : suppression impossible', OLD.number USING ERRCODE = 'check_violation';
    END IF;
    RETURN OLD;
  END IF;
  IF OLD.status <> 'PLANIFIE' AND current_setting('app.internal', true) IS DISTINCT FROM 'on' AND
     (to_jsonb(NEW) - 'notes' - 'updated_at') IS DISTINCT FROM (to_jsonb(OLD) - 'notes' - 'updated_at') THEN
    RAISE EXCEPTION 'Ordre de coupe % lancé : seules les notes sont modifiables', OLD.number USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;
CREATE TRIGGER cutting_orders_lock BEFORE UPDATE OR DELETE ON cutting_orders
  FOR EACH ROW EXECUTE FUNCTION trg_cutting_order_lock();

CREATE OR REPLACE FUNCTION trg_shipment_child_lock() RETURNS trigger AS $$
DECLARE st TEXT;
BEGIN
  SELECT status INTO st FROM shipments WHERE id = COALESCE(NEW.shipment_id, OLD.shipment_id);
  IF st IS NOT NULL AND st <> 'PREPARATION' THEN
    RAISE EXCEPTION 'Expédition validée : colisage non modifiable' USING ERRCODE = 'check_violation';
  END IF;
  IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;
CREATE TRIGGER shipment_cartons_lock BEFORE INSERT OR UPDATE OR DELETE ON shipment_cartons
  FOR EACH ROW EXECUTE FUNCTION trg_shipment_child_lock();
CREATE TRIGGER shipment_lines_lock BEFORE INSERT OR UPDATE OR DELETE ON shipment_lines
  FOR EACH ROW EXECUTE FUNCTION trg_shipment_child_lock();

CREATE OR REPLACE FUNCTION trg_shipment_lock() RETURNS trigger AS $$
BEGIN
  IF TG_OP = 'DELETE' THEN
    IF OLD.status <> 'PREPARATION' THEN
      RAISE EXCEPTION 'Expédition % validée : suppression impossible', OLD.number USING ERRCODE = 'check_violation';
    END IF;
    RETURN OLD;
  END IF;
  IF OLD.status = 'EXPEDIEE' AND
     (to_jsonb(NEW) - 'notes' - 'updated_at') IS DISTINCT FROM (to_jsonb(OLD) - 'notes' - 'updated_at') THEN
    RAISE EXCEPTION 'Expédition % expédiée : non modifiable', OLD.number USING ERRCODE = 'check_violation';
  END IF;
  IF OLD.status = 'PRETE' AND (NEW.customer_id <> OLD.customer_id) THEN
    RAISE EXCEPTION 'Expédition % prête : client non modifiable', OLD.number USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;
CREATE TRIGGER shipments_lock BEFORE UPDATE OR DELETE ON shipments
  FOR EACH ROW EXECUTE FUNCTION trg_shipment_lock();

-- ---------------------------------------------------------------------
-- Vues de suivi
-- ---------------------------------------------------------------------

-- Avancement par paquet
CREATE VIEW v_bundle_progress AS
SELECT b.id AS bundle_id, b.bundle_code, b.cutting_order_id, b.variant_id, b.quantity AS cut_qty,
  COALESCE(SUM(e.quantity) FILTER (WHERE e.stage = 'ENTREE_CHAINE'), 0)   AS entered_qty,
  COALESCE(SUM(e.quantity) FILTER (WHERE e.stage = 'SORTIE_CHAINE'), 0)   AS sewn_qty,
  COALESCE(SUM(e.quantity) FILTER (WHERE e.stage = 'SORTIE_FINITION'), 0) AS finished_qty,
  COALESCE(SUM(e.quantity) FILTER (WHERE e.stage = 'CONTROLE_OK'), 0)     AS ok_qty,
  COALESCE(SUM(e.quantity) FILTER (WHERE e.stage = 'RETOUCHE'), 0)        AS rework_qty,
  COALESCE(SUM(e.quantity) FILTER (WHERE e.stage = 'REBUT'), 0)           AS reject_qty
FROM cut_bundles b LEFT JOIN production_events e ON e.bundle_id = b.id
GROUP BY b.id;

-- Rendement de coupe
CREATE VIEW v_cutting_yield AS
SELECT co.id AS cutting_order_id, co.number, co.status, co.marker_length_m, co.plies, co.ply_allowance_m,
  ROUND((co.marker_length_m + co.ply_allowance_m) * co.plies, 2)                     AS theoretical_m,
  COALESCE((SELECT SUM(issued_m)   FROM cutting_order_rolls r WHERE r.cutting_order_id = co.id), 0) AS issued_m,
  COALESCE((SELECT SUM(consumed_m) FROM cutting_order_rolls r WHERE r.cutting_order_id = co.id), 0) AS consumed_m,
  COALESCE((SELECT SUM(end_bit_m)  FROM cutting_order_rolls r WHERE r.cutting_order_id = co.id), 0) AS end_bit_m,
  COALESCE((SELECT SUM(returned_m) FROM cutting_order_rolls r WHERE r.cutting_order_id = co.id), 0) AS returned_m,
  COALESCE((SELECT SUM(planned_qty) FROM cutting_order_sizes s WHERE s.cutting_order_id = co.id), 0) AS planned_pieces,
  COALESCE((SELECT SUM(cut_qty)     FROM cutting_order_sizes s WHERE s.cutting_order_id = co.id), 0) AS cut_pieces
FROM cutting_orders co;

-- Suivi d'une commande par variante : commandé, coupé, contrôlé OK, rebuté, expédié
CREATE VIEW v_order_progress AS
SELECT ol.order_id, ol.id AS order_line_id, ol.variant_id, v.sku, v.article_id, v.color_id, v.size_item_id,
  ol.quantity AS ordered_qty,
  COALESCE((SELECT SUM(b.cut_qty) FROM v_bundle_progress b JOIN cutting_orders co ON co.id = b.cutting_order_id
             WHERE co.order_id = ol.order_id AND b.variant_id = ol.variant_id AND co.status <> 'ANNULE'), 0) AS cut_qty,
  COALESCE((SELECT SUM(b.ok_qty) FROM v_bundle_progress b JOIN cutting_orders co ON co.id = b.cutting_order_id
             WHERE co.order_id = ol.order_id AND b.variant_id = ol.variant_id), 0) AS ok_qty,
  COALESCE((SELECT SUM(b.reject_qty) FROM v_bundle_progress b JOIN cutting_orders co ON co.id = b.cutting_order_id
             WHERE co.order_id = ol.order_id AND b.variant_id = ol.variant_id), 0) AS reject_qty,
  COALESCE((SELECT SUM(sl.quantity) FROM shipment_lines sl JOIN shipments sh ON sh.id = sl.shipment_id
             WHERE sl.order_line_id = ol.id AND sh.status = 'EXPEDIEE'), 0) AS shipped_qty
FROM customer_order_lines ol JOIN article_variants v ON v.id = ol.variant_id;

-- ---------------------------------------------------------------------
-- Apurement v3 : justifié par l'export (nomenclature) et les chutes déclarées
-- ---------------------------------------------------------------------
DROP VIEW v_customs_clearance;
CREATE VIEW v_customs_clearance AS
WITH imported AS (
  SELECT customs_file_id, material_id, SUM(quantity) AS qty
  FROM customs_file_lines GROUP BY customs_file_id, material_id
), received AS (
  SELECT customs_file_id, material_id, SUM(quantity) AS qty
  FROM stock_movements WHERE kind = 'ENTREE' AND customs_file_id IS NOT NULL
  GROUP BY customs_file_id, material_id
), consumed AS (
  SELECT customs_file_id, material_id, SUM(quantity) AS qty
  FROM stock_movements WHERE customs_file_id IS NOT NULL AND kind = 'CONSOMMATION'
  GROUP BY customs_file_id, material_id
), in_stock AS (
  SELECT l.customs_file_id, l.material_id, SUM(l.quantity) AS qty
  FROM v_stock_lots l JOIN warehouses w ON w.id = l.warehouse_id
  WHERE l.customs_file_id IS NOT NULL AND w.kind <> 'CHUTES'
  GROUP BY l.customs_file_id, l.material_id
), exported AS (
  SELECT customs_file_id, material_id, SUM(quantity) AS qty
  FROM export_imputations WHERE customs_file_id IS NOT NULL GROUP BY customs_file_id, material_id
), wastes AS (
  SELECT customs_file_id, material_id, SUM(quantity) AS qty
  FROM waste_declarations GROUP BY customs_file_id, material_id
)
SELECT f.id AS customs_file_id, f.file_number, f.dum_number, f.regime, f.status, f.clearance_deadline,
       i.material_id, m.code AS material_code, m.label AS material_label, m.unit,
       i.qty                       AS imported_qty,
       COALESCE(r.qty, 0)          AS received_qty,
       COALESCE(c.qty, 0)          AS consumed_qty,
       COALESCE(s.qty, 0)          AS in_stock_qty,
       COALESCE(e.qty, 0)          AS exported_qty,
       COALESCE(w.qty, 0)          AS waste_qty,
       i.qty - COALESCE(e.qty, 0) - COALESCE(w.qty, 0)                    AS remaining_qty,
       COALESCE(c.qty, 0) - COALESCE(e.qty, 0) - COALESCE(w.qty, 0)       AS unjustified_qty
FROM imported i
JOIN customs_files f ON f.id = i.customs_file_id
JOIN materials m     ON m.id = i.material_id
LEFT JOIN received r ON r.customs_file_id = i.customs_file_id AND r.material_id = i.material_id
LEFT JOIN consumed c ON c.customs_file_id = i.customs_file_id AND c.material_id = i.material_id
LEFT JOIN in_stock s ON s.customs_file_id = i.customs_file_id AND s.material_id = i.material_id
LEFT JOIN exported e ON e.customs_file_id = i.customs_file_id AND e.material_id = i.material_id
LEFT JOIN wastes   w ON w.customs_file_id = i.customs_file_id AND w.material_id = i.material_id;
