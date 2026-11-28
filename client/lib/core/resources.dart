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
      this.inList = true});

  final String name;
  final String label;
  final FieldType type;
  final bool required;
  final List<String> choices;
  final String? refPath; // ressource liée (ex. 'suppliers')
  final String refLabel; // champ affiché pour la référence
  final bool inList;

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

class ResourceDef {
  const ResourceDef(this.path, this.title, this.fields,
      {this.writeRoles = const [], this.filterField});
  final String path;
  final String title;
  final List<FieldDef> fields;
  final List<String> writeRoles; // ADMIN toujours autorisé
  final String? filterField; // champ parent (ex. grid_id pour les tailles)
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
};
