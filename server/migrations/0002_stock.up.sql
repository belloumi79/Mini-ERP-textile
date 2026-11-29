-- =====================================================================
-- Phase 2 : stocks, rouleaux, traçabilité douanière
-- =====================================================================

-- Consommation d'un rouleau constatée au retour de coupe
ALTER TABLE stock_movements DROP CONSTRAINT stock_movements_kind_check;
ALTER TABLE stock_movements ADD CONSTRAINT stock_movements_kind_check CHECK (kind IN
  ('ENTREE','SORTIE_COUPE','SORTIE_ATELIER','RETOUR','TRANSFERT',
   'AJUSTEMENT_INVENTAIRE','CHUTE','EXPORT','CONSOMMATION'));

-- Numéro de bon (sortie / retour / transfert) regroupant plusieurs mouvements
ALTER TABLE stock_movements ADD COLUMN voucher_number TEXT;
CREATE INDEX stock_movements_voucher_idx ON stock_movements (voucher_number);

CREATE SEQUENCE voucher_seq;

-- Inventaire : lot douanier de la ligne
ALTER TABLE inventory_lines ADD COLUMN customs_file_id BIGINT REFERENCES customs_files(id);
CREATE INDEX inventory_lines_inv_idx ON inventory_lines (inventory_id);
CREATE INDEX receipt_lines_receipt_idx ON receipt_lines (receipt_id);
CREATE INDEX fabric_rolls_receipt_line_idx ON fabric_rolls (receipt_line_id);
CREATE INDEX fabric_rolls_warehouse_idx ON fabric_rolls (warehouse_id, status);

-- Stock par lot : dépôt × matière × coloris × dossier douanier
CREATE VIEW v_stock_lots AS
SELECT w_id AS warehouse_id, material_id, color_id, customs_file_id, SUM(qty) AS quantity
FROM (
  SELECT to_warehouse_id   AS w_id, material_id, color_id, customs_file_id,  quantity AS qty
    FROM stock_movements WHERE to_warehouse_id IS NOT NULL
  UNION ALL
  SELECT from_warehouse_id AS w_id, material_id, color_id, customs_file_id, -quantity AS qty
    FROM stock_movements WHERE from_warehouse_id IS NOT NULL
) m
GROUP BY w_id, material_id, color_id, customs_file_id;

-- ---------------------------------------------------------------------
-- Verrous : un document validé ne se modifie plus
-- ---------------------------------------------------------------------
CREATE OR REPLACE FUNCTION trg_receipt_lock() RETURNS trigger AS $$
BEGIN
  IF TG_OP = 'DELETE' THEN
    IF OLD.status <> 'BROUILLON' THEN
      RAISE EXCEPTION 'Bon d''entrée % non modifiable (statut %)', OLD.number, OLD.status USING ERRCODE = 'check_violation';
    END IF;
    RETURN OLD;
  END IF;
  IF OLD.status <> 'BROUILLON' AND
     (to_jsonb(NEW) - 'notes' - 'updated_at') IS DISTINCT FROM (to_jsonb(OLD) - 'notes' - 'updated_at') THEN
    RAISE EXCEPTION 'Bon d''entrée % non modifiable (statut %)', OLD.number, OLD.status USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;
CREATE TRIGGER receipts_lock BEFORE UPDATE OR DELETE ON receipts
  FOR EACH ROW EXECUTE FUNCTION trg_receipt_lock();

CREATE OR REPLACE FUNCTION trg_receipt_line_lock() RETURNS trigger AS $$
DECLARE st TEXT;
BEGIN
  SELECT status INTO st FROM receipts WHERE id = COALESCE(NEW.receipt_id, OLD.receipt_id);
  IF st IS NOT NULL AND st <> 'BROUILLON' THEN
    RAISE EXCEPTION 'Lignes d''un bon validé ou annulé non modifiables' USING ERRCODE = 'check_violation';
  END IF;
  IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;
CREATE TRIGGER receipt_lines_lock BEFORE INSERT OR UPDATE OR DELETE ON receipt_lines
  FOR EACH ROW EXECUTE FUNCTION trg_receipt_line_lock();

-- Rouleau : ses caractéristiques sont figées dès qu'il a un mouvement
CREATE OR REPLACE FUNCTION trg_roll_lock() RETURNS trigger AS $$
BEGIN
  IF EXISTS (SELECT 1 FROM stock_movements WHERE roll_id = OLD.id) THEN
    IF TG_OP = 'DELETE' THEN
      RAISE EXCEPTION 'Rouleau % déjà mouvementé : suppression impossible', OLD.roll_number USING ERRCODE = 'check_violation';
    END IF;
    IF NEW.roll_number <> OLD.roll_number OR NEW.material_id <> OLD.material_id
       OR NEW.color_id IS DISTINCT FROM OLD.color_id
       OR NEW.length_declared_m IS DISTINCT FROM OLD.length_declared_m
       OR NEW.length_measured_m IS DISTINCT FROM OLD.length_measured_m
       OR NEW.receipt_line_id IS DISTINCT FROM OLD.receipt_line_id
       OR NEW.customs_file_id IS DISTINCT FROM OLD.customs_file_id THEN
      RAISE EXCEPTION 'Rouleau % déjà mouvementé : caractéristiques figées (corriger par inventaire)', OLD.roll_number
        USING ERRCODE = 'check_violation';
    END IF;
  END IF;
  IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;
CREATE TRIGGER fabric_rolls_lock BEFORE UPDATE OR DELETE ON fabric_rolls
  FOR EACH ROW EXECUTE FUNCTION trg_roll_lock();

CREATE OR REPLACE FUNCTION trg_inventory_line_lock() RETURNS trigger AS $$
DECLARE st TEXT;
BEGIN
  SELECT status INTO st FROM inventories WHERE id = COALESCE(NEW.inventory_id, OLD.inventory_id);
  IF st IS NOT NULL AND st <> 'EN_COURS' THEN
    RAISE EXCEPTION 'Inventaire clôturé : lignes non modifiables' USING ERRCODE = 'check_violation';
  END IF;
  IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;
CREATE TRIGGER inventory_lines_lock BEFORE INSERT OR UPDATE OR DELETE ON inventory_lines
  FOR EACH ROW EXECUTE FUNCTION trg_inventory_line_lock();

CREATE OR REPLACE FUNCTION trg_inventory_lock() RETURNS trigger AS $$
BEGIN
  IF OLD.status <> 'EN_COURS' THEN
    RAISE EXCEPTION 'Inventaire % clôturé', OLD.number USING ERRCODE = 'check_violation';
  END IF;
  IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;
CREATE TRIGGER inventories_lock BEFORE UPDATE OR DELETE ON inventories
  FOR EACH ROW EXECUTE FUNCTION trg_inventory_lock();

-- Un rouleau naît sur une ligne de bon d'entrée en brouillon
CREATE OR REPLACE FUNCTION trg_roll_insert_check() RETURNS trigger AS $$
DECLARE st TEXT;
BEGIN
  SELECT r.status INTO st FROM receipt_lines l JOIN receipts r ON r.id = l.receipt_id WHERE l.id = NEW.receipt_line_id;
  IF st IS DISTINCT FROM 'BROUILLON' THEN
    RAISE EXCEPTION 'Un rouleau se saisit sur une ligne de bon d''entrée en brouillon' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;
CREATE TRIGGER fabric_rolls_insert_check BEFORE INSERT ON fabric_rolls
  FOR EACH ROW EXECUTE FUNCTION trg_roll_insert_check();

-- Les mouvements sont des écritures : jamais modifiés ni supprimés
CREATE OR REPLACE FUNCTION trg_movement_readonly() RETURNS trigger AS $$
BEGIN
  RAISE EXCEPTION 'Mouvement de stock non modifiable : passer une écriture de correction' USING ERRCODE = 'check_violation';
END $$ LANGUAGE plpgsql;
CREATE TRIGGER stock_movements_readonly BEFORE UPDATE OR DELETE ON stock_movements
  FOR EACH ROW EXECUTE FUNCTION trg_movement_readonly();

-- ---------------------------------------------------------------------
-- Apurement v2 : ajoute le stock restant par dossier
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
  FROM stock_movements
  WHERE customs_file_id IS NOT NULL AND kind IN ('CONSOMMATION','EXPORT')
  GROUP BY customs_file_id, material_id
), in_stock AS (
  SELECT l.customs_file_id, l.material_id, SUM(l.quantity) AS qty
  FROM v_stock_lots l JOIN warehouses w ON w.id = l.warehouse_id
  WHERE l.customs_file_id IS NOT NULL AND w.kind <> 'CHUTES'
  GROUP BY l.customs_file_id, l.material_id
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
       COALESCE(w.qty, 0)          AS waste_qty,
       i.qty - COALESCE(c.qty, 0) - COALESCE(w.qty, 0) AS remaining_qty
FROM imported i
JOIN customs_files f ON f.id = i.customs_file_id
JOIN materials m     ON m.id = i.material_id
LEFT JOIN received r ON r.customs_file_id = i.customs_file_id AND r.material_id = i.material_id
LEFT JOIN consumed c ON c.customs_file_id = i.customs_file_id AND c.material_id = i.material_id
LEFT JOIN in_stock s ON s.customs_file_id = i.customs_file_id AND s.material_id = i.material_id
LEFT JOIN wastes   w ON w.customs_file_id = i.customs_file_id AND w.material_id = i.material_id;
