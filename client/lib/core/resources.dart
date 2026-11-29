/// Description des référentiels affichés par l'écran générique.
library;

enum FieldType { text, integer, decimal, boolean, choice, reference, date }

class FieldDef {
  const FieldDef(this.name, this.label,
      {this.type = FieldType.text,
      this.required = false,
      this.choices = const [],
      this.refPath,
      this.refLabel = 'code',
      this.inList = true,
      this.editable = true});

  final String name;
  final String label;
  final FieldType type;
  final bool required;
  final List<String> choices;
  final String? refPath; // ressource liée (ex. 'suppliers')
  final String refLabel; // champ affiché pour la référence
  final bool inList;
  final bool editable; // false = affiché seulement (ex. statut calculé par le serveur)

  /// Convertit la saisie texte en valeur JSON (null si vide).
  Object? parse(String raw) {
    final v = raw.trim();
    if (v.isEmpty) return null;
    switch (type) {
      case FieldType.integer:
      case FieldType.reference:
        return int.tryParse(v);
      case FieldType.decimal:
        return double.tryParse(v.replaceAll(',', '.'));
      default:
        return v;
    }
  }

  /// Message d'erreur de validation, ou null si la saisie est correcte.
  String? validate(String raw) {
    final v = raw.trim();
    if (v.isEmpty) return required ? 'Obligatoire' : null;
    if ((type == FieldType.integer || type == FieldType.reference) && int.tryParse(v) == null) {
      return 'Nombre entier attendu';
    }
    if (type == FieldType.decimal && double.tryParse(v.replaceAll(',', '.')) == null) {
      return 'Nombre attendu';
    }
    if (type == FieldType.date && !RegExp(r'^\d{4}-\d{2}-\d{2}$').hasMatch(v)) {
      return 'Format AAAA-MM-JJ';
    }
    return null;
  }
}

/// Action métier sur une ligne : POST /<path>/<id>/<suffix>.
enum ActionKind { post, list, info, screen }

class RowAction {
  const RowAction(this.label, this.suffix,
      {this.roles = const [], this.confirm, this.whenStatus, this.kind = ActionKind.post, this.fields = const []});
  final String label;
  final String suffix; // chemin après /<path>/<id>/ ; pour screen : clé de rowScreens
  final List<String> roles;
  final String? confirm;
  final String? whenStatus; // visible seulement si row['status'] vaut l'une des valeurs (séparées par ,)
  final ActionKind kind;
  final List<FieldDef> fields; // colonnes pour ActionKind.list
  bool visibleFor(Map<String, dynamic> row) =>
      whenStatus == null || whenStatus!.split(',').contains('${row['status']}');
}

class ResourceDef {
  const ResourceDef(this.path, this.title, this.fields,
      {this.writeRoles = const [], this.filterField, this.readOnly = false, this.actions = const [], this.canDelete = true});
  final String path;
  final String title;
  final List<FieldDef> fields;
  final List<String> writeRoles; // ADMIN toujours autorisé
  final String? filterField; // champ parent (ex. grid_id pour les tailles)
  final bool readOnly;
  final List<RowAction> actions;
  final bool canDelete;
}

const _prod = ['DIRECTION', 'CHEF_PRODUCTION'];
const _store = ['DIRECTION', 'MAGASINIER'];

const materialCategories = ['TISSU', 'DOUBLURE', 'FIL', 'BOUTON', 'FERMETURE', 'ETIQUETTE', 'EMBALLAGE', 'AUTRE'];
const units = ['M', 'KG', 'PCE', 'CONE', 'M2', 'ROULEAU'];

const sizeGridItems = ResourceDef('size-grid-items', 'Tailles', [
  FieldDef('grid_id', 'Grille', type: FieldType.reference, required: true, refPath: 'size-grids'),
  FieldDef('size_code', 'Taille', required: true),
  FieldDef('position', 'Ordre', type: FieldType.integer),
], writeRoles: _prod, filterField: 'grid_id');

const articleColors = ResourceDef('article-colors', 'Coloris de l\'article', [
  FieldDef('article_id', 'Article', type: FieldType.reference, required: true, refPath: 'articles'),
  FieldDef('color_id', 'Coloris', type: FieldType.reference, required: true, refPath: 'colors'),
], writeRoles: _prod, filterField: 'article_id');

const bomLines = ResourceDef('bom-lines', 'Nomenclature (BOM)', [
  FieldDef('article_id', 'Article', type: FieldType.reference, required: true, refPath: 'articles'),
  FieldDef('material_id', 'Matière', type: FieldType.reference, required: true, refPath: 'materials'),
  FieldDef('color_id', 'Coloris (vide = tous)', type: FieldType.reference, refPath: 'colors'),
  FieldDef('size_item_id', 'Taille (vide = toutes)', type: FieldType.reference, refPath: 'size-grid-items', refLabel: 'size_code'),
  FieldDef('consumption', 'Conso. unitaire', type: FieldType.decimal, required: true),
  FieldDef('waste_rate', 'Perte %', type: FieldType.decimal),
  FieldDef('placement', 'Emplacement'),
  FieldDef('notes', 'Notes', inList: false),
], writeRoles: _prod, filterField: 'article_id');

const customsFileLines = ResourceDef('customs-file-lines', 'Lignes du dossier', [
  FieldDef('customs_file_id', 'Dossier', type: FieldType.reference, required: true, refPath: 'customs-files', refLabel: 'file_number'),
  FieldDef('material_id', 'Matière', type: FieldType.reference, required: true, refPath: 'materials'),
  FieldDef('quantity', 'Quantité', type: FieldType.decimal, required: true),
  FieldDef('unit', 'Unité', type: FieldType.choice, choices: units, required: true),
  FieldDef('value', 'Valeur', type: FieldType.decimal),
  FieldDef('currency', 'Devise'),
], writeRoles: ['DIRECTION', 'TRANSIT'], filterField: 'customs_file_id');

// ---------------------------------------------------------------------
// Phase 2 : magasin, rouleaux, inventaires, apurement
// ---------------------------------------------------------------------
const _stock = ['DIRECTION', 'MAGASINIER'];

const fabricRollFields = [
  FieldDef('roll_number', 'N° rouleau', required: true),
  FieldDef('material_id', 'Tissu', type: FieldType.reference, required: true, refPath: 'materials'),
  FieldDef('color_id', 'Coloris', type: FieldType.reference, refPath: 'colors'),
  FieldDef('dye_lot', 'Bain'),
  FieldDef('width_cm', 'Laize (cm)', type: FieldType.decimal),
  FieldDef('length_declared_m', 'Métrage déclaré', type: FieldType.decimal),
  FieldDef('length_measured_m', 'Métrage mesuré', type: FieldType.decimal),
  FieldDef('weight_declared_kg', 'Poids déclaré (kg)', type: FieldType.decimal, inList: false),
  FieldDef('weight_measured_kg', 'Poids mesuré (kg)', type: FieldType.decimal, inList: false),
  FieldDef('remaining_m', 'Reste', type: FieldType.decimal, editable: false),
  FieldDef('warehouse_id', 'Dépôt', type: FieldType.reference, refPath: 'warehouses', editable: false),
  FieldDef('status', 'Statut', editable: false),
  FieldDef('receipt_line_id', 'Ligne de réception', type: FieldType.integer, required: true, inList: false),
];

const receiptRolls = ResourceDef('fabric-rolls', 'Rouleaux', fabricRollFields,
    writeRoles: _stock, filterField: 'receipt_line_id', actions: [RowAction('Historique', 'history')]);

const receiptLines = ResourceDef('receipt-lines', 'Lignes du bon', [
  FieldDef('receipt_id', 'Bon', type: FieldType.reference, required: true, refPath: 'receipts', refLabel: 'number'),
  FieldDef('material_id', 'Matière', type: FieldType.reference, required: true, refPath: 'materials'),
  FieldDef('color_id', 'Coloris', type: FieldType.reference, refPath: 'colors'),
  FieldDef('lot_number', 'Lot fournisseur'),
  FieldDef('quantity_declared', 'Qté déclarée', type: FieldType.decimal, required: true),
  FieldDef('quantity_received', 'Qté reçue (rouleaux : calculée)', type: FieldType.decimal, required: true),
], writeRoles: _stock, filterField: 'receipt_id');

const inventoryLines = ResourceDef('inventory-lines', 'Comptage', [
  FieldDef('inventory_id', 'Inventaire', type: FieldType.reference, required: true, refPath: 'inventories', refLabel: 'number'),
  FieldDef('material_id', 'Matière', type: FieldType.reference, required: true, refPath: 'materials'),
  FieldDef('color_id', 'Coloris', type: FieldType.reference, refPath: 'colors'),
  FieldDef('roll_id', 'Rouleau', type: FieldType.reference, refPath: 'fabric-rolls', refLabel: 'roll_number'),
  FieldDef('customs_file_id', 'Dossier', type: FieldType.reference, refPath: 'customs-files', refLabel: 'file_number'),
  FieldDef('theoretical_qty', 'Théorique', type: FieldType.decimal, editable: false),
  FieldDef('counted_qty', 'Compté', type: FieldType.decimal),
], writeRoles: _stock, filterField: 'inventory_id');

const stockScreens = <ResourceDef>[
  ResourceDef('stock', 'Stock par dépôt', [
    FieldDef('warehouse', 'Dépôt'),
    FieldDef('material_code', 'Matière'),
    FieldDef('material_label', 'Désignation'),
    FieldDef('color', 'Coloris'),
    FieldDef('quantity', 'Quantité', type: FieldType.decimal),
    FieldDef('unit', 'Unité'),
    FieldDef('rolls', 'Rouleaux', type: FieldType.integer),
  ], readOnly: true),
  ResourceDef('stock/lots', 'Stock par dossier DUM', [
    FieldDef('warehouse', 'Dépôt'),
    FieldDef('material_code', 'Matière'),
    FieldDef('color', 'Coloris'),
    FieldDef('file_number', 'Dossier'),
    FieldDef('dum_number', 'DUM'),
    FieldDef('quantity', 'Quantité', type: FieldType.decimal),
    FieldDef('unit', 'Unité'),
  ], readOnly: true),
  ResourceDef('receipts', 'Bons d\'entrée', [
    FieldDef('number', 'N° bon', required: true),
    FieldDef('receipt_date', 'Date', type: FieldType.date),
    FieldDef('supplier_id', 'Fournisseur', type: FieldType.reference, required: true, refPath: 'suppliers', refLabel: 'name'),
    FieldDef('customs_file_id', 'Dossier AT / DUM', type: FieldType.reference, refPath: 'customs-files', refLabel: 'file_number'),
    FieldDef('warehouse_id', 'Dépôt', type: FieldType.reference, required: true, refPath: 'warehouses'),
    FieldDef('status', 'Statut', editable: false),
    FieldDef('notes', 'Notes', inList: false),
  ], writeRoles: _stock, actions: [
    RowAction('Valider l\'entrée en stock', 'validate', roles: _stock, whenStatus: 'BROUILLON',
        confirm: 'Les quantités entrent en stock et le bon devient non modifiable.'),
    RowAction('Annuler le bon', 'cancel', roles: _stock, whenStatus: 'BROUILLON', confirm: 'Annuler ce brouillon ?'),
  ]),
  ResourceDef('fabric-rolls', 'Rouleaux', fabricRollFields,
      writeRoles: _stock, actions: [RowAction('Historique', 'history')]),
  ResourceDef('inventories', 'Inventaires', [
    FieldDef('number', 'N° inventaire', required: true),
    FieldDef('inventory_date', 'Date', type: FieldType.date),
    FieldDef('warehouse_id', 'Dépôt', type: FieldType.reference, required: true, refPath: 'warehouses'),
    FieldDef('status', 'Statut', editable: false),
    FieldDef('notes', 'Notes', inList: false),
  ], writeRoles: _stock, actions: [
    RowAction('Initialiser avec le stock théorique', 'snapshot', roles: _stock, whenStatus: 'EN_COURS'),
    RowAction('Valider et passer les écarts', 'validate', roles: _stock, whenStatus: 'EN_COURS',
        confirm: 'Les écarts deviennent des ajustements de stock. L\'inventaire sera clôturé.'),
  ]),
  ResourceDef('stock-movements', 'Mouvements', [
    FieldDef('movement_date', 'Date'),
    FieldDef('kind', 'Type'),
    FieldDef('voucher_number', 'N° bon'),
    FieldDef('material_id', 'Matière', type: FieldType.reference, refPath: 'materials'),
    FieldDef('roll_id', 'Rouleau', type: FieldType.reference, refPath: 'fabric-rolls', refLabel: 'roll_number'),
    FieldDef('quantity', 'Quantité', type: FieldType.decimal),
    FieldDef('from_warehouse_id', 'De', type: FieldType.reference, refPath: 'warehouses'),
    FieldDef('to_warehouse_id', 'Vers', type: FieldType.reference, refPath: 'warehouses'),
    FieldDef('customs_file_id', 'Dossier', type: FieldType.reference, refPath: 'customs-files', refLabel: 'file_number'),
  ], readOnly: true),
  ResourceDef('customs/clearance', 'Apurement', [
    FieldDef('file_number', 'Dossier'),
    FieldDef('dum_number', 'DUM'),
    FieldDef('clearance_deadline', 'Échéance'),
    FieldDef('material_code', 'Matière'),
    FieldDef('imported_qty', 'Importé', type: FieldType.decimal),
    FieldDef('received_qty', 'Reçu', type: FieldType.decimal),
    FieldDef('consumed_qty', 'Consommé', type: FieldType.decimal),
    FieldDef('in_stock_qty', 'En stock', type: FieldType.decimal),
    FieldDef('exported_qty', 'Exporté (BOM)', type: FieldType.decimal),
    FieldDef('waste_qty', 'Chutes décl.', type: FieldType.decimal),
    FieldDef('remaining_qty', 'Reliquat', type: FieldType.decimal),
    FieldDef('unjustified_qty', 'Écart conso.', type: FieldType.decimal),
  ], readOnly: true),
  ResourceDef('waste-declarations', 'Déclarations de chutes', [
    FieldDef('customs_file_id', 'Dossier', type: FieldType.reference, required: true, refPath: 'customs-files', refLabel: 'file_number'),
    FieldDef('material_id', 'Matière', type: FieldType.reference, required: true, refPath: 'materials'),
    FieldDef('kind', 'Nature', type: FieldType.choice, choices: ['CHUTE', 'DECHET', 'REBUT'], required: true),
    FieldDef('quantity', 'Quantité', type: FieldType.decimal, required: true),
    FieldDef('declared_on', 'Date', type: FieldType.date),
    FieldDef('reference', 'Référence'),
    FieldDef('notes', 'Notes', inList: false),
  ], writeRoles: ['DIRECTION', 'TRANSIT']),
];

// ---------------------------------------------------------------------
// Phase 3 : commandes, coupe, atelier, expéditions
// ---------------------------------------------------------------------
const _sales = ['DIRECTION'];
const _prod = ['DIRECTION', 'CHEF_PRODUCTION'];
const _ship = ['DIRECTION', 'TRANSIT', 'MAGASINIER'];

const _bundleFields = [
  FieldDef('bundle_code', 'Paquet'),
  FieldDef('sku', 'SKU'),
  FieldDef('size_code', 'Taille'),
  FieldDef('cut_qty', 'Coupé', type: FieldType.integer),
  FieldDef('entered_qty', 'Entré chaîne', type: FieldType.integer),
  FieldDef('sewn_qty', 'Sorti chaîne', type: FieldType.integer),
  FieldDef('finished_qty', 'Fini', type: FieldType.integer),
  FieldDef('ok_qty', 'OK', type: FieldType.integer),
  FieldDef('rework_qty', 'Retouches', type: FieldType.integer),
  FieldDef('reject_qty', 'Rebuts', type: FieldType.integer),
];

const orderLines = ResourceDef('customer-order-lines', 'Lignes', [
  FieldDef('order_id', 'Commande', type: FieldType.reference, required: true, refPath: 'customer-orders', refLabel: 'number'),
  FieldDef('variant_id', 'SKU', type: FieldType.reference, required: true, refPath: 'article-variants', refLabel: 'sku'),
  FieldDef('quantity', 'Quantité', type: FieldType.integer, required: true),
  FieldDef('unit_price', 'Prix unitaire', type: FieldType.decimal),
], writeRoles: _sales, filterField: 'order_id');

const cuttingSizes = ResourceDef('cutting-order-sizes', 'Placement (tailles)', [
  FieldDef('cutting_order_id', 'Ordre', type: FieldType.reference, required: true, refPath: 'cutting-orders', refLabel: 'number'),
  FieldDef('size_item_id', 'Taille', type: FieldType.reference, required: true, refPath: 'size-grid-items', refLabel: 'size_code'),
  FieldDef('ratio', 'Pièces par pli', type: FieldType.integer),
  FieldDef('planned_qty', 'Prévu', type: FieldType.integer),
  FieldDef('cut_qty', 'Coupé', type: FieldType.integer, editable: false),
], writeRoles: _prod, filterField: 'cutting_order_id');

const shipmentCartons = ResourceDef('shipment-cartons', 'Cartons', [
  FieldDef('shipment_id', 'Expédition', type: FieldType.reference, required: true, refPath: 'shipments', refLabel: 'number'),
  FieldDef('carton_number', 'N° carton', type: FieldType.integer, required: true),
  FieldDef('gross_kg', 'Brut (kg)', type: FieldType.decimal),
  FieldDef('net_kg', 'Net (kg)', type: FieldType.decimal),
  FieldDef('dimensions_cm', 'Dimensions (cm)'),
], writeRoles: _ship, filterField: 'shipment_id');

const shipmentLines = ResourceDef('shipment-lines', 'Lignes de colisage', [
  FieldDef('shipment_id', 'Expédition', type: FieldType.reference, required: true, refPath: 'shipments', refLabel: 'number'),
  FieldDef('carton_id', 'Carton (id)', type: FieldType.integer),
  FieldDef('order_line_id', 'Ligne de commande (id)', type: FieldType.integer),
  FieldDef('variant_id', 'SKU', type: FieldType.reference, required: true, refPath: 'article-variants', refLabel: 'sku'),
  FieldDef('quantity', 'Quantité', type: FieldType.integer, required: true),
], writeRoles: _ship, filterField: 'shipment_id');

const productionScreens = <ResourceDef>[
  ResourceDef('customer-orders', 'Commandes clients', [
    FieldDef('number', 'N° commande', required: true),
    FieldDef('customer_id', 'Client', type: FieldType.reference, required: true, refPath: 'customers', refLabel: 'name'),
    FieldDef('customer_po', 'PO client'),
    FieldDef('order_date', 'Date', type: FieldType.date),
    FieldDef('commitment_date', 'Engagement', type: FieldType.date),
    FieldDef('ship_date', 'Expédition prévue', type: FieldType.date),
    FieldDef('incoterm', 'Incoterm', inList: false),
    FieldDef('currency', 'Devise', inList: false),
    FieldDef('status', 'Statut', editable: false),
    FieldDef('notes', 'Notes', inList: false),
  ], writeRoles: _sales, actions: [
    RowAction('Saisir les quantités (grille)', 'order-matrix', kind: ActionKind.screen),
    RowAction('Confirmer', 'confirm', roles: _sales, whenStatus: 'BROUILLON',
        confirm: 'Les lignes deviennent non modifiables et la commande part en production.'),
    RowAction('Repasser en brouillon', 'draft', roles: _sales, whenStatus: 'CONFIRMEE'),
    RowAction('Besoins matière', 'requirements', kind: ActionKind.list, fields: [
      FieldDef('material_code', 'Matière'),
      FieldDef('material_label', 'Désignation'),
      FieldDef('unit', 'Unité'),
      FieldDef('required_qty', 'Besoin', type: FieldType.decimal),
      FieldDef('stock_qty', 'Stock', type: FieldType.decimal),
      FieldDef('shortage_qty', 'Manque', type: FieldType.decimal),
    ]),
    RowAction('Avancement', 'progress', kind: ActionKind.list, fields: [
      FieldDef('sku', 'SKU'),
      FieldDef('ordered_qty', 'Commandé', type: FieldType.integer),
      FieldDef('cut_qty', 'Coupé', type: FieldType.integer),
      FieldDef('ok_qty', 'Contrôlé OK', type: FieldType.integer),
      FieldDef('reject_qty', 'Rebuts', type: FieldType.integer),
      FieldDef('shipped_qty', 'Expédié', type: FieldType.integer),
    ]),
    RowAction('Annuler', 'cancel', roles: _sales, whenStatus: 'BROUILLON,CONFIRMEE', confirm: 'Annuler la commande ?'),
    RowAction('Clôturer', 'close', roles: _sales, whenStatus: 'CONFIRMEE,EN_PRODUCTION,EXPEDIEE', confirm: 'Clôturer la commande ?'),
  ]),
  ResourceDef('cutting-orders', 'Ordres de coupe', [
    FieldDef('number', 'N° OC', required: true),
    FieldDef('order_id', 'Commande', type: FieldType.reference, refPath: 'customer-orders', refLabel: 'number'),
    FieldDef('article_id', 'Article', type: FieldType.reference, required: true, refPath: 'articles'),
    FieldDef('color_id', 'Coloris', type: FieldType.reference, required: true, refPath: 'colors'),
    FieldDef('material_id', 'Tissu', type: FieldType.reference, refPath: 'materials'),
    FieldDef('planned_date', 'Date prévue', type: FieldType.date),
    FieldDef('marker_length_m', 'Long. placement (m)', type: FieldType.decimal),
    FieldDef('plies', 'Plis', type: FieldType.integer),
    FieldDef('ply_allowance_m', 'Surlongueur / pli (m)', type: FieldType.decimal, inList: false),
    FieldDef('status', 'Statut', editable: false),
    FieldDef('notes', 'Notes', inList: false),
  ], writeRoles: _prod, actions: [
    RowAction('Reprendre les quantités de la commande', 'fill-from-order', roles: _prod, whenStatus: 'PLANIFIE'),
    RowAction('Lancer la coupe (sortir les rouleaux)', 'cutting-start', roles: _prod, whenStatus: 'PLANIFIE', kind: ActionKind.screen),
    RowAction('Ajouter des rouleaux', 'cutting-add', roles: _prod, whenStatus: 'EN_COUPE', kind: ActionKind.screen),
    RowAction('Terminer la coupe', 'cutting-complete', roles: _prod, whenStatus: 'EN_COUPE', kind: ActionKind.screen),
    RowAction('Rendement', 'yield', kind: ActionKind.info),
    RowAction('Paquets', 'bundles', kind: ActionKind.list, fields: _bundleFields),
    RowAction('Clôturer', 'close', roles: _prod, whenStatus: 'COUPE'),
    RowAction('Annuler', 'cancel', roles: _prod, whenStatus: 'PLANIFIE', confirm: 'Annuler cet ordre de coupe ?'),
  ]),
  ResourceDef('production/wip', 'En-cours atelier', [
    FieldDef('cutting_order', 'OC'),
    ..._bundleFields,
    FieldDef('wip_qty', 'En cours', type: FieldType.integer),
  ], readOnly: true),
  ResourceDef('production/daily', 'Production du jour', [
    FieldDef('workstation', 'Poste'),
    FieldDef('workstation_label', 'Libellé'),
    FieldDef('stage', 'Étape'),
    FieldDef('quantity', 'Pièces', type: FieldType.integer),
    FieldDef('events', 'Saisies', type: FieldType.integer),
  ], readOnly: true),
  ResourceDef('shipments', 'Expéditions', [
    FieldDef('number', 'N° expédition', required: true),
    FieldDef('customer_id', 'Client', type: FieldType.reference, required: true, refPath: 'customers', refLabel: 'name'),
    FieldDef('ship_date', 'Date', type: FieldType.date),
    FieldDef('invoice_number', 'Facture'),
    FieldDef('export_declaration', 'Décl. export'),
    FieldDef('transport_mode', 'Transport', type: FieldType.choice, choices: ['ROUTE', 'MER', 'AIR', 'EXPRESS']),
    FieldDef('container_number', 'Conteneur', inList: false),
    FieldDef('status', 'Statut', editable: false),
    FieldDef('notes', 'Notes', inList: false),
  ], writeRoles: _ship, actions: [
    RowAction('Colisage : ajouter des cartons', 'pack', roles: _ship, whenStatus: 'PREPARATION', kind: ActionKind.screen),
    RowAction('Liste de colisage', 'packing-list', kind: ActionKind.list, fields: [
      FieldDef('carton_number', 'Carton', type: FieldType.integer),
      FieldDef('order_number', 'Commande'),
      FieldDef('sku', 'SKU'),
      FieldDef('quantity', 'Qté', type: FieldType.integer),
      FieldDef('gross_kg', 'Brut', type: FieldType.decimal),
      FieldDef('net_kg', 'Net', type: FieldType.decimal),
    ]),
    RowAction('Valider le colisage', 'ready', roles: _ship, whenStatus: 'PREPARATION',
        confirm: 'Contrôle des produits finis disponibles ; le colisage devient non modifiable.'),
    RowAction('Rouvrir le colisage', 'unready', roles: _ship, whenStatus: 'PRETE'),
    RowAction('Expédier', 'ship', roles: ['DIRECTION', 'TRANSIT'], whenStatus: 'PRETE',
        confirm: 'La déclaration d\'export doit être saisie. La matière incorporée sera imputée sur les dossiers AT.'),
  ]),
  ResourceDef('production-events', 'Saisies atelier', [
    FieldDef('event_at', 'Date'),
    FieldDef('stage', 'Étape'),
    FieldDef('bundle_id', 'Paquet', type: FieldType.reference, refPath: 'cut-bundles', refLabel: 'bundle_code'),
    FieldDef('workstation_id', 'Poste', type: FieldType.reference, refPath: 'workstations'),
    FieldDef('quantity', 'Qté', type: FieldType.integer),
    FieldDef('notes', 'Notes'),
  ], readOnly: true),
  ResourceDef('export-imputations', 'Imputations export', [
    FieldDef('shipment_id', 'Expédition', type: FieldType.reference, refPath: 'shipments', refLabel: 'number'),
    FieldDef('customs_file_id', 'Dossier', type: FieldType.reference, refPath: 'customs-files', refLabel: 'file_number'),
    FieldDef('material_id', 'Matière', type: FieldType.reference, refPath: 'materials'),
    FieldDef('quantity', 'Quantité', type: FieldType.decimal),
  ], readOnly: true),
];

/// Écrans de premier niveau du menu Référentiels.
const referentials = <ResourceDef>[
  ResourceDef('articles', 'Articles', [
    FieldDef('code', 'Réf. interne', required: true),
    FieldDef('customer_ref', 'Réf. client'),
    FieldDef('label', 'Désignation', required: true),
    FieldDef('customer_id', 'Donneur d\'ordre', type: FieldType.reference, refPath: 'customers', refLabel: 'name'),
    FieldDef('season_id', 'Saison', type: FieldType.reference, refPath: 'seasons'),
    FieldDef('family_id', 'Famille', type: FieldType.reference, refPath: 'article-families'),
    FieldDef('size_grid_id', 'Grille tailles', type: FieldType.reference, required: true, refPath: 'size-grids'),
    FieldDef('hs_code', 'Code SH', inList: false),
    FieldDef('description', 'Description', inList: false),
    FieldDef('active', 'Actif', type: FieldType.boolean),
  ], writeRoles: _prod),
  ResourceDef('size-grids', 'Grilles de tailles', [
    FieldDef('code', 'Code', required: true),
    FieldDef('label', 'Libellé', required: true),
    FieldDef('active', 'Actif', type: FieldType.boolean),
  ], writeRoles: _prod),
  ResourceDef('colors', 'Coloris', [
    FieldDef('code', 'Code', required: true),
    FieldDef('label', 'Libellé', required: true),
    FieldDef('pantone', 'Pantone'),
    FieldDef('active', 'Actif', type: FieldType.boolean),
  ], writeRoles: _prod),
  ResourceDef('materials', 'Matières & fournitures', [
    FieldDef('code', 'Code', required: true),
    FieldDef('label', 'Désignation', required: true),
    FieldDef('category', 'Catégorie', type: FieldType.choice, choices: materialCategories, required: true),
    FieldDef('unit', 'Unité', type: FieldType.choice, choices: units, required: true),
    FieldDef('width_cm', 'Laize (cm)', type: FieldType.decimal),
    FieldDef('weight_gsm', 'Grammage (g/m²)', type: FieldType.decimal, inList: false),
    FieldDef('composition', 'Composition', inList: false),
    FieldDef('hs_code', 'Code SH', inList: false),
    FieldDef('default_supplier_id', 'Fournisseur', type: FieldType.reference, refPath: 'suppliers', refLabel: 'name'),
    FieldDef('roll_tracked', 'Suivi rouleau', type: FieldType.boolean),
    FieldDef('active', 'Actif', type: FieldType.boolean, inList: false),
  ], writeRoles: ['DIRECTION', 'MAGASINIER', 'CHEF_PRODUCTION']),
  ResourceDef('customers', 'Donneurs d\'ordre', [
    FieldDef('code', 'Code', required: true),
    FieldDef('name', 'Raison sociale', required: true),
    FieldDef('country', 'Pays'),
    FieldDef('currency', 'Devise'),
    FieldDef('vat_number', 'N° TVA', inList: false),
    FieldDef('email', 'E-mail', inList: false),
    FieldDef('phone', 'Téléphone', inList: false),
    FieldDef('address', 'Adresse', inList: false),
    FieldDef('active', 'Actif', type: FieldType.boolean),
  ], writeRoles: ['DIRECTION']),
  ResourceDef('suppliers', 'Fournisseurs', [
    FieldDef('code', 'Code', required: true),
    FieldDef('name', 'Raison sociale', required: true),
    FieldDef('kind', 'Type', type: FieldType.choice, choices: ['LOCAL', 'ETRANGER'], required: true),
    FieldDef('country', 'Pays'),
    FieldDef('vat_number', 'N° TVA', inList: false),
    FieldDef('email', 'E-mail', inList: false),
    FieldDef('phone', 'Téléphone', inList: false),
    FieldDef('address', 'Adresse', inList: false),
    FieldDef('active', 'Actif', type: FieldType.boolean),
  ], writeRoles: ['DIRECTION', 'MAGASINIER', 'TRANSIT']),
  ResourceDef('seasons', 'Saisons', [
    FieldDef('code', 'Code', required: true),
    FieldDef('label', 'Libellé', required: true),
    FieldDef('year', 'Année', type: FieldType.integer),
  ], writeRoles: ['DIRECTION']),
  ResourceDef('article-families', 'Familles d\'articles', [
    FieldDef('code', 'Code', required: true),
    FieldDef('label', 'Libellé', required: true),
  ], writeRoles: _prod),
  ResourceDef('warehouses', 'Dépôts', [
    FieldDef('code', 'Code', required: true),
    FieldDef('label', 'Libellé', required: true),
    FieldDef('kind', 'Type', type: FieldType.choice,
        choices: ['MAGASIN', 'COUPE', 'ATELIER', 'EXPEDITION', 'CHUTES'], required: true),
    FieldDef('active', 'Actif', type: FieldType.boolean),
  ], writeRoles: _store),
  ResourceDef('workstations', 'Chaînes & postes', [
    FieldDef('code', 'Code', required: true),
    FieldDef('label', 'Libellé', required: true),
    FieldDef('kind', 'Type', type: FieldType.choice,
        choices: ['CHAINE', 'POSTE', 'FINITION', 'CONTROLE_QUALITE', 'REPASSAGE', 'EMBALLAGE'], required: true),
    FieldDef('active', 'Actif', type: FieldType.boolean),
  ], writeRoles: _prod),
  ResourceDef('customs-files', 'Dossiers douane (AT / DUM)', [
    FieldDef('file_number', 'N° dossier', required: true),
    FieldDef('dum_number', 'N° DUM'),
    FieldDef('regime', 'Régime', type: FieldType.choice, choices: ['AT', 'SUSPENSIF', 'DROIT_COMMUN'], required: true),
    FieldDef('supplier_id', 'Fournisseur', type: FieldType.reference, refPath: 'suppliers', refLabel: 'name'),
    FieldDef('declaration_date', 'Date déclaration', type: FieldType.date),
    FieldDef('clearance_deadline', 'Délai apurement', type: FieldType.date),
    FieldDef('customs_office', 'Bureau', inList: false),
    FieldDef('status', 'Statut', type: FieldType.choice, choices: ['OUVERT', 'PARTIEL', 'APURE', 'CLOTURE']),
    FieldDef('notes', 'Notes', inList: false),
  ], writeRoles: ['DIRECTION', 'TRANSIT']),
];

/// Sous-écrans accessibles depuis une ligne (ex. tailles d'une grille).
const childScreens = <String, List<ResourceDef>>{
  'size-grids': [sizeGridItems],
  'articles': [articleColors, bomLines],
  'customs-files': [customsFileLines],
  'receipts': [receiptLines],
  'receipt-lines': [receiptRolls],
  'inventories': [inventoryLines],
  'customer-orders': [orderLines],
  'cutting-orders': [cuttingSizes],
  'shipments': [shipmentCartons, shipmentLines],
};
