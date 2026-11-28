-- =====================================================================
-- Mini-ERP Textile Loi 72 — schéma initial (Phase 1, couvre les 5 modules)
-- PostgreSQL 16
-- =====================================================================

-- ---------------------------------------------------------------------
-- Fonctions utilitaires : updated_at + journal d'audit
-- ---------------------------------------------------------------------
CREATE OR REPLACE FUNCTION trg_set_updated_at() RETURNS trigger AS $$
BEGIN
  NEW.updated_at := now();
  RETURN NEW;
END $$ LANGUAGE plpgsql;

CREATE TABLE audit_log (
  id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  table_name  TEXT        NOT NULL,
  record_id   TEXT,
  action      TEXT        NOT NULL CHECK (action IN ('INSERT','UPDATE','DELETE')),
  user_id     BIGINT,
  changed_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  old_data    JSONB,
  new_data    JSONB
);
CREATE INDEX audit_log_table_record_idx ON audit_log (table_name, record_id);
CREATE INDEX audit_log_changed_at_idx   ON audit_log (changed_at);
CREATE INDEX audit_log_user_idx         ON audit_log (user_id);

-- L'API pose l'utilisateur courant dans la transaction :
--   SELECT set_config('app.user_id', '<id>', true);
CREATE OR REPLACE FUNCTION trg_audit() RETURNS trigger AS $$
DECLARE
  uid BIGINT := NULLIF(current_setting('app.user_id', true), '')::BIGINT;
  o   JSONB;
  n   JSONB;
BEGIN
  -- les secrets ne sont jamais copiés dans le journal
  IF TG_OP <> 'INSERT' THEN o := to_jsonb(OLD) - 'password_hash'; END IF;
  IF TG_OP <> 'DELETE' THEN n := to_jsonb(NEW) - 'password_hash'; END IF;

  IF TG_OP = 'UPDATE' AND (n - 'updated_at') IS NOT DISTINCT FROM (o - 'updated_at') THEN
    RETURN NEW;
  END IF;

  INSERT INTO audit_log(table_name, record_id, action, user_id, old_data, new_data)
  VALUES (TG_TABLE_NAME, COALESCE(n, o)->>'id', TG_OP, uid, o, n);

  IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;

-- ---------------------------------------------------------------------
-- Module 5 : utilisateurs, rôles, jetons
-- ---------------------------------------------------------------------
CREATE TABLE users (
  id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  username       TEXT NOT NULL UNIQUE CHECK (username ~ '^[a-z0-9._-]{3,40}$'),
  full_name      TEXT NOT NULL,
  password_hash  TEXT NOT NULL,
  role           TEXT NOT NULL CHECK (role IN ('ADMIN','DIRECTION','MAGASINIER','CHEF_PRODUCTION','TRANSIT')),
  active         BOOLEAN NOT NULL DEFAULT true,
  last_login_at  TIMESTAMPTZ,
  created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE refresh_tokens (
  id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  user_id      BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  token_hash   TEXT NOT NULL UNIQUE,
  family_id    UUID NOT NULL,
  expires_at   TIMESTAMPTZ NOT NULL,
  revoked_at   TIMESTAMPTZ,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX refresh_tokens_user_idx   ON refresh_tokens (user_id);
CREATE INDEX refresh_tokens_family_idx ON refresh_tokens (family_id);

-- ---------------------------------------------------------------------
-- Module 1 : référentiels & grilles matricielles
-- ---------------------------------------------------------------------
CREATE TABLE size_grids (
  id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  code        TEXT NOT NULL UNIQUE,
  label       TEXT NOT NULL,
  active      BOOLEAN NOT NULL DEFAULT true,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE size_grid_items (
  id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  grid_id     BIGINT NOT NULL REFERENCES size_grids(id) ON DELETE CASCADE,
  size_code   TEXT NOT NULL,
  position    INT  NOT NULL DEFAULT 0,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (grid_id, size_code)
);

CREATE TABLE colors (
  id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  code        TEXT NOT NULL UNIQUE,
  label       TEXT NOT NULL,
  pantone     TEXT,
  active      BOOLEAN NOT NULL DEFAULT true,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE article_families (
  id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  code        TEXT NOT NULL UNIQUE,
  label       TEXT NOT NULL,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE seasons (
  id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  code        TEXT NOT NULL UNIQUE,           -- ex. SS27, FW27
  label       TEXT NOT NULL,
  year        INT CHECK (year BETWEEN 2000 AND 2100),
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Donneurs d'ordre (clients étrangers)
CREATE TABLE customers (
  id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  code        TEXT NOT NULL UNIQUE,
  name        TEXT NOT NULL,
  country     TEXT,                            -- ISO 3166 alpha-2
  address     TEXT,
  vat_number  TEXT,
  email       TEXT,
  phone       TEXT,
  currency    TEXT NOT NULL DEFAULT 'EUR' CHECK (currency ~ '^[A-Z]{3}$'),
  active      BOOLEAN NOT NULL DEFAULT true,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Fournisseurs : LOCAL ou ETRANGER (intrants sous régime suspensif / AT)
CREATE TABLE suppliers (
  id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  code        TEXT NOT NULL UNIQUE,
  name        TEXT NOT NULL,
  kind        TEXT NOT NULL CHECK (kind IN ('LOCAL','ETRANGER')),
  country     TEXT,
  address     TEXT,
  vat_number  TEXT,
  email       TEXT,
  phone       TEXT,
  active      BOOLEAN NOT NULL DEFAULT true,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Matières : tissus, doublures, mercerie, fournitures, emballages
CREATE TABLE materials (
  id                  BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  code                TEXT NOT NULL UNIQUE,
  label               TEXT NOT NULL,
  category            TEXT NOT NULL CHECK (category IN
                        ('TISSU','DOUBLURE','FIL','BOUTON','FERMETURE','ETIQUETTE','EMBALLAGE','AUTRE')),
  unit                TEXT NOT NULL CHECK (unit IN ('M','KG','PCE','CONE','M2','ROULEAU')),
  width_cm            NUMERIC(8,2) CHECK (width_cm > 0),     -- laize
  weight_gsm          NUMERIC(8,2) CHECK (weight_gsm > 0),   -- grammage
  composition         TEXT,
  hs_code             TEXT,                                   -- nomenclature douanière
  default_supplier_id BIGINT REFERENCES suppliers(id),
  roll_tracked        BOOLEAN NOT NULL DEFAULT false,         -- suivi au rouleau
  active              BOOLEAN NOT NULL DEFAULT true,
  created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE articles (
  id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  code          TEXT NOT NULL UNIQUE,         -- référence interne
  customer_ref  TEXT,                         -- référence donneur d'ordre
  label         TEXT NOT NULL,
  description   TEXT,
  customer_id   BIGINT REFERENCES customers(id),
  season_id     BIGINT REFERENCES seasons(id),
  family_id     BIGINT REFERENCES article_families(id),
  size_grid_id  BIGINT NOT NULL REFERENCES size_grids(id),
  hs_code       TEXT,
  active        BOOLEAN NOT NULL DEFAULT true,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX articles_customer_ref_idx ON articles (customer_ref);
CREATE INDEX articles_customer_idx     ON articles (customer_id);

-- Coloris proposés pour un article
CREATE TABLE article_colors (
  id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  article_id  BIGINT NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
  color_id    BIGINT NOT NULL REFERENCES colors(id),
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (article_id, color_id)
);

-- Variantes (SKU) = article × coloris × taille
CREATE TABLE article_variants (
  id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  article_id    BIGINT NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
  color_id      BIGINT NOT NULL REFERENCES colors(id),
  size_item_id  BIGINT NOT NULL REFERENCES size_grid_items(id),
  sku           TEXT NOT NULL UNIQUE,
  barcode       TEXT UNIQUE,
  active        BOOLEAN NOT NULL DEFAULT true,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (article_id, color_id, size_item_id)
);

-- La taille d'une variante doit appartenir à la grille de son article
CREATE OR REPLACE FUNCTION trg_check_variant_size() RETURNS trigger AS $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM size_grid_items s JOIN articles a ON a.size_grid_id = s.grid_id
    WHERE s.id = NEW.size_item_id AND a.id = NEW.article_id) THEN
    RAISE EXCEPTION 'La taille % n''appartient pas à la grille de l''article %', NEW.size_item_id, NEW.article_id
      USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;

-- Nomenclature (BOM) : consommation unitaire par article, éventuellement par coloris / taille
CREATE TABLE bom_lines (
  id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  article_id    BIGINT NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
  material_id   BIGINT NOT NULL REFERENCES materials(id),
  color_id      BIGINT REFERENCES colors(id),          -- NULL = tous coloris
  size_item_id  BIGINT REFERENCES size_grid_items(id), -- NULL = toutes tailles
  consumption   NUMERIC(12,4) NOT NULL CHECK (consumption > 0),
  waste_rate    NUMERIC(5,2)  NOT NULL DEFAULT 0 CHECK (waste_rate >= 0 AND waste_rate < 100),
  placement     TEXT,                                  -- ex. corps, col, poche
  notes         TEXT,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX bom_lines_uniq ON bom_lines
  (article_id, material_id, COALESCE(color_id, 0), COALESCE(size_item_id, 0), COALESCE(placement, ''));

-- ---------------------------------------------------------------------
-- Module 2 : stocks, rouleaux, traçabilité douanière Loi 72
-- ---------------------------------------------------------------------
CREATE TABLE warehouses (
  id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  code        TEXT NOT NULL UNIQUE,
  label       TEXT NOT NULL,
  kind        TEXT NOT NULL CHECK (kind IN ('MAGASIN','COUPE','ATELIER','EXPEDITION','CHUTES')),
  active      BOOLEAN NOT NULL DEFAULT true,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Dossiers d'importation / admission temporaire (DUM)
CREATE TABLE customs_files (
  id                BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  file_number       TEXT NOT NULL UNIQUE,
  dum_number        TEXT,
  regime            TEXT NOT NULL CHECK (regime IN ('AT','SUSPENSIF','DROIT_COMMUN')),
  supplier_id       BIGINT REFERENCES suppliers(id),
  declaration_date  DATE,
  customs_office    TEXT,
  clearance_deadline DATE,                   -- délai d'apurement
  status            TEXT NOT NULL DEFAULT 'OUVERT' CHECK (status IN ('OUVERT','PARTIEL','APURE','CLOTURE')),
  notes             TEXT,
  created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX customs_files_dum_idx  ON customs_files (dum_number);
CREATE INDEX customs_files_date_idx ON customs_files (declaration_date);

CREATE TABLE customs_file_lines (
  id                BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  customs_file_id   BIGINT NOT NULL REFERENCES customs_files(id) ON DELETE CASCADE,
  material_id       BIGINT NOT NULL REFERENCES materials(id),
  quantity          NUMERIC(14,3) NOT NULL CHECK (quantity > 0),
  unit              TEXT NOT NULL,
  value             NUMERIC(14,2),
  currency          TEXT CHECK (currency ~ '^[A-Z]{3}$'),
  hs_code           TEXT,
  created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX customs_file_lines_file_idx ON customs_file_lines (customs_file_id);

-- Bons d'entrée
CREATE TABLE receipts (
  id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  number           TEXT NOT NULL UNIQUE,
  receipt_date     DATE NOT NULL DEFAULT current_date,
  supplier_id      BIGINT NOT NULL REFERENCES suppliers(id),
  customs_file_id  BIGINT REFERENCES customs_files(id),
  warehouse_id     BIGINT NOT NULL REFERENCES warehouses(id),
  status           TEXT NOT NULL DEFAULT 'BROUILLON' CHECK (status IN ('BROUILLON','VALIDE','ANNULE')),
  notes            TEXT,
  created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX receipts_date_idx ON receipts (receipt_date);

CREATE TABLE receipt_lines (
  id                    BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  receipt_id            BIGINT NOT NULL REFERENCES receipts(id) ON DELETE CASCADE,
  material_id           BIGINT NOT NULL REFERENCES materials(id),
  color_id              BIGINT REFERENCES colors(id),
  lot_number            TEXT,
  quantity_declared     NUMERIC(14,3) NOT NULL CHECK (quantity_declared >= 0),
  quantity_received     NUMERIC(14,3) NOT NULL CHECK (quantity_received >= 0),
  customs_file_line_id  BIGINT REFERENCES customs_file_lines(id),
  created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at            TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Rouleaux de tissu
CREATE TABLE fabric_rolls (
  id                  BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  roll_number         TEXT NOT NULL UNIQUE,
  material_id         BIGINT NOT NULL REFERENCES materials(id),
  color_id            BIGINT REFERENCES colors(id),
  dye_lot             TEXT,                          -- bain de teinture
  width_cm            NUMERIC(8,2) CHECK (width_cm > 0),
  length_declared_m   NUMERIC(10,2) CHECK (length_declared_m >= 0),
  length_measured_m   NUMERIC(10,2) CHECK (length_measured_m >= 0),
  weight_declared_kg  NUMERIC(10,3) CHECK (weight_declared_kg >= 0),
  weight_measured_kg  NUMERIC(10,3) CHECK (weight_measured_kg >= 0),
  remaining_m         NUMERIC(10,2) CHECK (remaining_m >= 0),
  receipt_line_id     BIGINT REFERENCES receipt_lines(id),
  customs_file_id     BIGINT REFERENCES customs_files(id),
  warehouse_id        BIGINT REFERENCES warehouses(id),
  status              TEXT NOT NULL DEFAULT 'EN_STOCK' CHECK (status IN
                        ('EN_STOCK','RESERVE','EN_COUPE','CONSOMME','RETOURNE')),
  created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX fabric_rolls_material_idx ON fabric_rolls (material_id, color_id, dye_lot);
CREATE INDEX fabric_rolls_customs_idx  ON fabric_rolls (customs_file_id);

-- Mouvements de stock (quantité toujours positive ; sens donné par from/to)
CREATE TABLE stock_movements (
  id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  movement_date    TIMESTAMPTZ NOT NULL DEFAULT now(),
  kind             TEXT NOT NULL CHECK (kind IN
                     ('ENTREE','SORTIE_COUPE','SORTIE_ATELIER','RETOUR','TRANSFERT',
                      'AJUSTEMENT_INVENTAIRE','CHUTE','EXPORT')),
  material_id      BIGINT NOT NULL REFERENCES materials(id),
  color_id         BIGINT REFERENCES colors(id),
  roll_id          BIGINT REFERENCES fabric_rolls(id),
  customs_file_id  BIGINT REFERENCES customs_files(id),
  quantity         NUMERIC(14,3) NOT NULL CHECK (quantity > 0),
  from_warehouse_id BIGINT REFERENCES warehouses(id),
  to_warehouse_id   BIGINT REFERENCES warehouses(id),
  document_type    TEXT,          -- RECEIPT, CUTTING_ORDER, INVENTORY, ...
  document_id      BIGINT,
  user_id          BIGINT REFERENCES users(id),
  notes            TEXT,
  created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
  CHECK (from_warehouse_id IS NOT NULL OR to_warehouse_id IS NOT NULL),
  CHECK (from_warehouse_id IS DISTINCT FROM to_warehouse_id)
);
CREATE INDEX stock_movements_material_idx ON stock_movements (material_id, color_id);
CREATE INDEX stock_movements_date_idx     ON stock_movements (movement_date);
CREATE INDEX stock_movements_customs_idx  ON stock_movements (customs_file_id);
CREATE INDEX stock_movements_roll_idx     ON stock_movements (roll_id);

CREATE TABLE inventories (
  id              BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  number          TEXT NOT NULL UNIQUE,
  inventory_date  DATE NOT NULL DEFAULT current_date,
  warehouse_id    BIGINT NOT NULL REFERENCES warehouses(id),
  status          TEXT NOT NULL DEFAULT 'EN_COURS' CHECK (status IN ('EN_COURS','VALIDE','ANNULE')),
  notes           TEXT,
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE inventory_lines (
  id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  inventory_id     BIGINT NOT NULL REFERENCES inventories(id) ON DELETE CASCADE,
  material_id      BIGINT NOT NULL REFERENCES materials(id),
  color_id         BIGINT REFERENCES colors(id),
  roll_id          BIGINT REFERENCES fabric_rolls(id),
  theoretical_qty  NUMERIC(14,3) NOT NULL DEFAULT 0,
  counted_qty      NUMERIC(14,3) CHECK (counted_qty >= 0),
  created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Stock courant par dépôt / matière / coloris
CREATE VIEW v_stock_levels AS
SELECT w_id AS warehouse_id, material_id, color_id, SUM(qty) AS quantity
FROM (
  SELECT to_warehouse_id   AS w_id, material_id, color_id,  quantity AS qty FROM stock_movements WHERE to_warehouse_id IS NOT NULL
  UNION ALL
  SELECT from_warehouse_id AS w_id, material_id, color_id, -quantity AS qty FROM stock_movements WHERE from_warehouse_id IS NOT NULL
) m
GROUP BY w_id, material_id, color_id;

-- ---------------------------------------------------------------------
-- Module 3 : commandes, coupe, suivi de production
-- ---------------------------------------------------------------------
CREATE TABLE customer_orders (
  id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  number           TEXT NOT NULL UNIQUE,
  customer_id      BIGINT NOT NULL REFERENCES customers(id),
  customer_po      TEXT,
  order_date       DATE NOT NULL DEFAULT current_date,
  commitment_date  DATE,                     -- date d'engagement
  ship_date        DATE,                     -- date d'expédition prévue
  incoterm         TEXT,
  currency         TEXT NOT NULL DEFAULT 'EUR' CHECK (currency ~ '^[A-Z]{3}$'),
  status           TEXT NOT NULL DEFAULT 'BROUILLON' CHECK (status IN
                     ('BROUILLON','CONFIRMEE','EN_PRODUCTION','EXPEDIEE','CLOTUREE','ANNULEE')),
  notes            TEXT,
  created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX customer_orders_customer_idx ON customer_orders (customer_id);
CREATE INDEX customer_orders_ship_idx     ON customer_orders (ship_date);

CREATE TABLE customer_order_lines (
  id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  order_id    BIGINT NOT NULL REFERENCES customer_orders(id) ON DELETE CASCADE,
  variant_id  BIGINT NOT NULL REFERENCES article_variants(id),
  quantity    INT NOT NULL CHECK (quantity > 0),
  unit_price  NUMERIC(12,4) CHECK (unit_price >= 0),
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (order_id, variant_id)
);

CREATE TABLE cutting_orders (
  id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  number           TEXT NOT NULL UNIQUE,
  order_id         BIGINT REFERENCES customer_orders(id),
  article_id       BIGINT NOT NULL REFERENCES articles(id),
  color_id         BIGINT NOT NULL REFERENCES colors(id),
  material_id      BIGINT REFERENCES materials(id),   -- tissu principal coupé
  planned_date     DATE,
  marker_length_m  NUMERIC(8,3) CHECK (marker_length_m > 0),  -- longueur du placement
  plies            INT CHECK (plies > 0),                       -- nombre de plis du matelas
  status           TEXT NOT NULL DEFAULT 'PLANIFIE' CHECK (status IN ('PLANIFIE','EN_COUPE','COUPE','CLOTURE','ANNULE')),
  notes            TEXT,
  created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE cutting_order_sizes (
  id                BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  cutting_order_id  BIGINT NOT NULL REFERENCES cutting_orders(id) ON DELETE CASCADE,
  size_item_id      BIGINT NOT NULL REFERENCES size_grid_items(id),
  ratio             INT NOT NULL DEFAULT 1 CHECK (ratio >= 0),  -- pièces par pli
  planned_qty       INT NOT NULL DEFAULT 0 CHECK (planned_qty >= 0),
  cut_qty           INT NOT NULL DEFAULT 0 CHECK (cut_qty >= 0),
  created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (cutting_order_id, size_item_id)
);

CREATE TABLE cutting_order_rolls (
  id                BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  cutting_order_id  BIGINT NOT NULL REFERENCES cutting_orders(id) ON DELETE CASCADE,
  roll_id           BIGINT NOT NULL REFERENCES fabric_rolls(id),
  issued_m          NUMERIC(10,2) NOT NULL CHECK (issued_m > 0),
  consumed_m        NUMERIC(10,2) CHECK (consumed_m >= 0),
  end_bit_m         NUMERIC(10,2) CHECK (end_bit_m >= 0),   -- chute / bout de rouleau
  returned_m        NUMERIC(10,2) CHECK (returned_m >= 0),
  created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (cutting_order_id, roll_id)
);

-- Paquets / lots de coupe (étiquette QR)
CREATE TABLE cut_bundles (
  id                BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  bundle_code       TEXT NOT NULL UNIQUE,
  cutting_order_id  BIGINT NOT NULL REFERENCES cutting_orders(id) ON DELETE CASCADE,
  variant_id        BIGINT NOT NULL REFERENCES article_variants(id),
  quantity          INT NOT NULL CHECK (quantity > 0),
  created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE workstations (
  id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  code        TEXT NOT NULL UNIQUE,
  label       TEXT NOT NULL,
  kind        TEXT NOT NULL CHECK (kind IN ('CHAINE','POSTE','FINITION','CONTROLE_QUALITE','REPASSAGE','EMBALLAGE')),
  active      BOOLEAN NOT NULL DEFAULT true,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE production_events (
  id                BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  event_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
  stage             TEXT NOT NULL CHECK (stage IN
                      ('ENTREE_CHAINE','SORTIE_CHAINE','SORTIE_FINITION','CONTROLE_OK','RETOUCHE','REBUT')),
  bundle_id         BIGINT REFERENCES cut_bundles(id),
  cutting_order_id  BIGINT REFERENCES cutting_orders(id),
  variant_id        BIGINT REFERENCES article_variants(id),
  workstation_id    BIGINT REFERENCES workstations(id),
  quantity          INT NOT NULL CHECK (quantity > 0),
  user_id           BIGINT REFERENCES users(id),
  notes             TEXT,
  created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
  CHECK (bundle_id IS NOT NULL OR (cutting_order_id IS NOT NULL AND variant_id IS NOT NULL))
);
CREATE INDEX production_events_co_idx   ON production_events (cutting_order_id);
CREATE INDEX production_events_date_idx ON production_events (event_at);

-- ---------------------------------------------------------------------
-- Module 4 : expéditions export & apurement
-- ---------------------------------------------------------------------
CREATE TABLE shipments (
  id                   BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  number               TEXT NOT NULL UNIQUE,
  customer_id          BIGINT NOT NULL REFERENCES customers(id),
  ship_date            DATE,
  invoice_number       TEXT,
  export_declaration   TEXT,          -- n° déclaration d'exportation
  transport_mode       TEXT CHECK (transport_mode IN ('ROUTE','MER','AIR','EXPRESS')),
  container_number     TEXT,
  status               TEXT NOT NULL DEFAULT 'PREPARATION' CHECK (status IN ('PREPARATION','PRETE','EXPEDIEE','ANNULEE')),
  notes                TEXT,
  created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX shipments_date_idx ON shipments (ship_date);

CREATE TABLE shipment_cartons (
  id              BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  shipment_id     BIGINT NOT NULL REFERENCES shipments(id) ON DELETE CASCADE,
  carton_number   INT NOT NULL CHECK (carton_number > 0),
  gross_kg        NUMERIC(8,3),
  net_kg          NUMERIC(8,3),
  dimensions_cm   TEXT,
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (shipment_id, carton_number)
);

CREATE TABLE shipment_lines (
  id              BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  shipment_id     BIGINT NOT NULL REFERENCES shipments(id) ON DELETE CASCADE,
  carton_id       BIGINT REFERENCES shipment_cartons(id) ON DELETE SET NULL,
  order_line_id   BIGINT REFERENCES customer_order_lines(id),
  variant_id      BIGINT NOT NULL REFERENCES article_variants(id),
  quantity        INT NOT NULL CHECK (quantity > 0),
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX shipment_lines_shipment_idx ON shipment_lines (shipment_id);

-- Chutes / déchets / rebuts déclarés en douane, imputés à un dossier
CREATE TABLE waste_declarations (
  id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  customs_file_id  BIGINT NOT NULL REFERENCES customs_files(id),
  material_id      BIGINT NOT NULL REFERENCES materials(id),
  kind             TEXT NOT NULL CHECK (kind IN ('CHUTE','DECHET','REBUT')),
  quantity         NUMERIC(14,3) NOT NULL CHECK (quantity > 0),
  declared_on      DATE NOT NULL DEFAULT current_date,
  reference        TEXT,
  notes            TEXT,
  created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Tableau d'apurement (première version) par dossier × matière :
--   importé  /  sorti en production (rouleaux consommés + sorties hors rouleaux)
--   chutes déclarées  /  reliquat à apurer
-- Le rapprochement avec les quantités exportées (via BOM) sera affiné en Phase 3.
CREATE VIEW v_customs_clearance AS
WITH imported AS (
  SELECT customs_file_id, material_id, SUM(quantity) AS qty
  FROM customs_file_lines GROUP BY customs_file_id, material_id
), consumed_rolls AS (
  SELECT r.customs_file_id, r.material_id, SUM(COALESCE(cr.consumed_m, 0)) AS qty
  FROM cutting_order_rolls cr JOIN fabric_rolls r ON r.id = cr.roll_id
  WHERE r.customs_file_id IS NOT NULL
  GROUP BY r.customs_file_id, r.material_id
), issued_other AS (
  SELECT customs_file_id, material_id, SUM(quantity) AS qty
  FROM stock_movements
  WHERE customs_file_id IS NOT NULL AND roll_id IS NULL AND kind IN ('SORTIE_COUPE','SORTIE_ATELIER')
  GROUP BY customs_file_id, material_id
), wastes AS (
  SELECT customs_file_id, material_id, SUM(quantity) AS qty
  FROM waste_declarations GROUP BY customs_file_id, material_id
)
SELECT f.id AS customs_file_id, f.file_number, f.dum_number, f.clearance_deadline,
       i.material_id,
       i.qty                                         AS imported_qty,
       COALESCE(c.qty, 0) + COALESCE(o.qty, 0)       AS consumed_qty,
       COALESCE(w.qty, 0)                            AS waste_qty,
       i.qty - COALESCE(c.qty, 0) - COALESCE(o.qty, 0) - COALESCE(w.qty, 0) AS remaining_qty
FROM imported i
JOIN customs_files f ON f.id = i.customs_file_id
LEFT JOIN consumed_rolls c ON c.customs_file_id = i.customs_file_id AND c.material_id = i.material_id
LEFT JOIN issued_other  o ON o.customs_file_id = i.customs_file_id AND o.material_id = i.material_id
LEFT JOIN wastes        w ON w.customs_file_id = i.customs_file_id AND w.material_id = i.material_id;

-- ---------------------------------------------------------------------
-- Déclencheurs : updated_at + audit sur toutes les tables métier
-- ---------------------------------------------------------------------
CREATE TRIGGER article_variants_size_chk BEFORE INSERT OR UPDATE ON article_variants
  FOR EACH ROW EXECUTE FUNCTION trg_check_variant_size();

DO $$
DECLARE t TEXT;
BEGIN
  FOREACH t IN ARRAY ARRAY[
    'users','size_grids','size_grid_items','colors','article_families','seasons',
    'customers','suppliers','materials','articles','article_colors','article_variants','bom_lines',
    'warehouses','customs_files','customs_file_lines','receipts','receipt_lines','fabric_rolls',
    'stock_movements','inventories','inventory_lines',
    'customer_orders','customer_order_lines','cutting_orders','cutting_order_sizes',
    'cutting_order_rolls','cut_bundles','workstations','production_events',
    'shipments','shipment_cartons','shipment_lines','waste_declarations']
  LOOP
    EXECUTE format('CREATE TRIGGER %I_updated BEFORE UPDATE ON %I FOR EACH ROW EXECUTE FUNCTION trg_set_updated_at()', t, t);
    EXECUTE format('CREATE TRIGGER %I_audit AFTER INSERT OR UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION trg_audit()', t, t);
  END LOOP;
END $$;

-- Le journal d'audit est en ajout seul
CREATE OR REPLACE FUNCTION trg_audit_readonly() RETURNS trigger AS $$
BEGIN
  RAISE EXCEPTION 'audit_log est en lecture seule';
END $$ LANGUAGE plpgsql;
CREATE TRIGGER audit_log_readonly BEFORE UPDATE OR DELETE ON audit_log
  FOR EACH ROW EXECUTE FUNCTION trg_audit_readonly();
