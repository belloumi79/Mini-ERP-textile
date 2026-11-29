import 'package:flutter/material.dart';

import '../core/api_client.dart';
import '../core/ref_cache.dart';

double? _num(String s) => double.tryParse(s.trim().replaceAll(',', '.'));

Future<void> _result(BuildContext context, String title, dynamic res, {List<String> extra = const []}) async {
  final notes = <String>[...extra];
  if (res is Map) {
    for (final w in (res['warnings'] as List? ?? const [])) {
      notes.add('$w');
    }
  }
  await showDialog<void>(
    context: context,
    builder: (c) => AlertDialog(
      title: Text(res == null ? 'Mis en attente (hors ligne)' : title),
      content: SingleChildScrollView(child: Text(notes.isEmpty ? 'Enregistré.' : notes.join('\n'))),
      actions: [FilledButton(onPressed: () => Navigator.pop(c), child: const Text('OK'))],
    ),
  );
}

class _ErrorText extends StatelessWidget {
  const _ErrorText(this.text);
  final String? text;
  @override
  Widget build(BuildContext context) => text == null
      ? const SizedBox.shrink()
      : Padding(
          padding: const EdgeInsets.symmetric(vertical: 8),
          child: Text(text!, style: TextStyle(color: Theme.of(context).colorScheme.error)),
        );
}

// ---------------------------------------------------------------------
// Grille de commande : coloris × tailles
// ---------------------------------------------------------------------
class OrderMatrixScreen extends StatefulWidget {
  const OrderMatrixScreen({super.key, required this.order});
  final Map<String, dynamic> order;
  @override
  State<OrderMatrixScreen> createState() => _OrderMatrixScreenState();
}

class _OrderMatrixScreenState extends State<OrderMatrixScreen> {
  List<Map<String, dynamic>> _articles = [];
  List<Map<String, dynamic>> _allArticles = [];
  List<Map<String, dynamic>> _allColors = [];
  final Map<String, TextEditingController> _ctrl = {};
  final Set<int> _extraColors = {};
  int? _articleId;
  Map<String, dynamic>? _data;
  String? _error;
  bool _busy = false;

  bool get _editable => widget.order['status'] == 'BROUILLON' && ApiClient.instance.hasRole(const ['DIRECTION']);

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load([int? articleId]) async {
    try {
      _allArticles = await RefCache.instance.rows('articles');
      _allColors = await RefCache.instance.rows('colors');
      final q = <String, String>{if (articleId != null) 'article_id': '$articleId'};
      final r = await ApiClient.instance.get('/customer-orders/${widget.order['id']}/matrix', q) as Map<String, dynamic>;
      _articles = (r['articles'] as List).cast<Map<String, dynamic>>();
      if (_articles.isNotEmpty) {
        _articleId = articleId ?? _articles.first['article']['id'] as int;
        _data = _articles.firstWhere((a) => a['article']['id'] == _articleId, orElse: () => _articles.first);
      }
      _ctrl.clear();
      for (final c in (_data?['cells'] as List? ?? const [])) {
        _ctrl['${c['color_id']}-${c['size_item_id']}'] = TextEditingController(text: '${c['ordered']}');
      }
      if (mounted) setState(() => _error = null);
    } catch (e) {
      if (mounted) setState(() => _error = ApiClient.describe(e));
    }
  }

  Map<String, dynamic>? _cell(int color, int size) {
    for (final c in (_data?['cells'] as List? ?? const [])) {
      if (c['color_id'] == color && c['size_item_id'] == size) return c as Map<String, dynamic>;
    }
    return null;
  }

  TextEditingController _c(int color, int size) =>
      _ctrl.putIfAbsent('$color-$size', () => TextEditingController());

  Future<void> _save() async {
    final colors = _colors();
    final sizes = (_data!['sizes'] as List).cast<Map<String, dynamic>>();
    final cells = <Map<String, dynamic>>[];
    for (final col in colors) {
      for (final s in sizes) {
        final t = _c(col['id'] as int, s['id'] as int).text.trim();
        final had = _cell(col['id'] as int, s['id'] as int) != null;
        if (t.isEmpty && !had) continue;
        final q = int.tryParse(t.isEmpty ? '0' : t);
        if (q == null || q < 0) {
          setState(() => _error = 'Quantité invalide : $t');
          return;
        }
        cells.add({'color_id': col['id'], 'size_item_id': s['id'], 'quantity': q});
      }
    }
    setState(() => _busy = true);
    try {
      await ApiClient.instance.write('PUT', '/customer-orders/${widget.order['id']}/matrix',
          {'article_id': _articleId, 'cells': cells}, label: 'Grille commande');
      await _load(_articleId);
      if (mounted) ScaffoldMessenger.of(context).showSnackBar(const SnackBar(content: Text('Grille enregistrée')));
    } catch (e) {
      setState(() => _error = ApiClient.describe(e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  List<Map<String, dynamic>> _colors() {
    final list = [...(_data?['colors'] as List? ?? const []).cast<Map<String, dynamic>>()];
    for (final id in _extraColors) {
      if (!list.any((c) => c['id'] == id)) {
        list.add(_allColors.firstWhere((c) => c['id'] == id));
      }
    }
    return list;
  }

  @override
  Widget build(BuildContext context) {
    final sizes = (_data?['sizes'] as List? ?? const []).cast<Map<String, dynamic>>();
    final colors = _colors();
    return Scaffold(
      appBar: AppBar(title: Text('Commande ${widget.order['number']}')),
      body: ListView(padding: const EdgeInsets.all(16), children: [
        Wrap(spacing: 16, runSpacing: 8, crossAxisAlignment: WrapCrossAlignment.center, children: [
          SizedBox(
            width: 320,
            child: DropdownButtonFormField<int>(
              value: _articleId,
              isExpanded: true,
              decoration: const InputDecoration(labelText: 'Article'),
              items: [
                for (final a in _allArticles)
                  DropdownMenuItem(value: a['id'] as int, child: Text('${a['code']} — ${a['label']}')),
              ],
              onChanged: (v) {
                _extraColors.clear();
                _load(v);
              },
            ),
          ),
          if (_editable && _data != null)
            SizedBox(
              width: 240,
              child: DropdownButtonFormField<int>(
                isExpanded: true,
                decoration: const InputDecoration(labelText: 'Ajouter un coloris'),
                items: [
                  for (final c in _allColors.where((c) => !colors.any((x) => x['id'] == c['id'])))
                    DropdownMenuItem(value: c['id'] as int, child: Text('${c['code']} — ${c['label']}')),
                ],
                onChanged: (v) => setState(() => _extraColors.add(v!)),
              ),
            ),
        ]),
        _ErrorText(_error),
        if (_data != null && sizes.isNotEmpty)
          SingleChildScrollView(
            scrollDirection: Axis.horizontal,
            child: DataTable(
              columns: [
                const DataColumn(label: Text('Coloris')),
                for (final s in sizes) DataColumn(label: Text('${s['size_code']}')),
                const DataColumn(label: Text('Total')),
              ],
              rows: [
                for (final col in colors)
                  DataRow(cells: [
                    DataCell(Text('${col['code']}')),
                    for (final s in sizes)
                      DataCell(_editable
                          ? SizedBox(
                              width: 70,
                              child: TextField(
                                controller: _c(col['id'] as int, s['id'] as int),
                                keyboardType: TextInputType.number,
                                textAlign: TextAlign.center,
                              ),
                            )
                          : Builder(builder: (_) {
                              final c = _cell(col['id'] as int, s['id'] as int);
                              return Text(c == null
                                  ? ''
                                  : '${c['ordered']}  (coupé ${c['cut']} · OK ${c['ok']} · exp. ${c['shipped']})');
                            })),
                    DataCell(Text('${(_data!['cells'] as List).where((c) => c['color_id'] == col['id']).fold<int>(0, (a, c) => a + (c['ordered'] as num).toInt())}')),
                  ]),
              ],
            ),
          )
        else if (_data == null && _error == null)
          const Padding(padding: EdgeInsets.all(24), child: Text('Choisissez un article.')),
        if (_editable && _data != null)
          Align(
            alignment: Alignment.centerRight,
            child: FilledButton.icon(
                onPressed: _busy ? null : _save, icon: const Icon(Icons.save), label: const Text('Enregistrer la grille')),
          ),
      ]),
    );
  }
}

// ---------------------------------------------------------------------
// Coupe : sortie des rouleaux
// ---------------------------------------------------------------------
class CuttingRollsScreen extends StatefulWidget {
  const CuttingRollsScreen({super.key, required this.cuttingOrder, required this.start});
  final Map<String, dynamic> cuttingOrder;
  final bool start;
  @override
  State<CuttingRollsScreen> createState() => _CuttingRollsScreenState();
}

class _CuttingRollsScreenState extends State<CuttingRollsScreen> {
  List<Map<String, dynamic>> _warehouses = [];
  List<Map<String, dynamic>> _rolls = [];
  final Set<int> _selected = {};
  int? _coupe;
  String? _error;
  bool _busy = false;

  Map<String, dynamic> get co => widget.cuttingOrder;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      _warehouses = (await RefCache.instance.rows('warehouses', reload: true)).where((w) => w['kind'] == 'COUPE').toList();
      if (_warehouses.length == 1) _coupe = _warehouses.first['id'] as int;
      if (co['material_id'] == null) {
        setState(() => _error = 'Renseignez le tissu de l\'ordre de coupe');
        return;
      }
      final r = await ApiClient.instance.get('/fabric-rolls',
          {'material_id': '${co['material_id']}', 'status': 'EN_STOCK', 'limit': '1000'}) as Map<String, dynamic>;
      _rolls = (r['items'] as List)
          .cast<Map<String, dynamic>>()
          .where((x) => x['color_id'] == null || x['color_id'] == co['color_id'])
          .toList()
        ..sort((a, b) => '${a['dye_lot']}${a['roll_number']}'.compareTo('${b['dye_lot']}${b['roll_number']}'));
      if (mounted) setState(() {});
    } catch (e) {
      if (mounted) setState(() => _error = ApiClient.describe(e));
    }
  }

  double get _total => _rolls
      .where((r) => _selected.contains(r['id']))
      .fold(0.0, (a, r) => a + (double.tryParse('${r['remaining_m']}') ?? 0));

  double get _need {
    final m = double.tryParse('${co['marker_length_m']}') ?? 0;
    final a = double.tryParse('${co['ply_allowance_m']}') ?? 0;
    final p = (co['plies'] as num?)?.toDouble() ?? 0;
    return (m + a) * p;
  }

  Future<void> _submit() async {
    if (_coupe == null || _selected.isEmpty) {
      setState(() => _error = 'Choisissez la salle de coupe et au moins un rouleau');
      return;
    }
    setState(() => _busy = true);
    try {
      final path = '/cutting-orders/${co['id']}/${widget.start ? 'start' : 'rolls'}';
      final res = await ApiClient.instance.write('POST', path, {'coupe_warehouse_id': _coupe, 'roll_ids': _selected.toList()},
          label: 'Sortie rouleaux ${co['number']}');
      if (!mounted) return;
      await _result(context, 'Rouleaux sortis vers la coupe', res,
          extra: [if (res is Map) 'Métrage sorti : ${res['issued_m']} m']);
      if (mounted) Navigator.pop(context);
    } catch (e) {
      setState(() => _error = ApiClient.describe(e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: Text('${widget.start ? 'Lancer' : 'Compléter'} la coupe ${co['number']}')),
      body: ListView(padding: const EdgeInsets.all(16), children: [
        DropdownButtonFormField<int>(
          value: _coupe,
          decoration: const InputDecoration(labelText: 'Salle de coupe'),
          items: [for (final w in _warehouses) DropdownMenuItem(value: w['id'] as int, child: Text('${w['code']} — ${w['label']}'))],
          onChanged: (v) => setState(() => _coupe = v),
        ),
        const SizedBox(height: 12),
        Text('Besoin du matelas : ${_need.toStringAsFixed(2)} m · sélectionné : ${_total.toStringAsFixed(2)} m',
            style: Theme.of(context).textTheme.titleMedium),
        _ErrorText(_error),
        for (final r in _rolls)
          CheckboxListTile(
            value: _selected.contains(r['id']),
            onChanged: (v) => setState(() => v == true ? _selected.add(r['id'] as int) : _selected.remove(r['id'])),
            title: Text('${r['roll_number']} · ${r['remaining_m']} m'),
            subtitle: Text('Bain ${r['dye_lot'] ?? '-'} · laize ${r['width_cm'] ?? '-'} cm'),
          ),
        if (_rolls.isEmpty) const Padding(padding: EdgeInsets.all(16), child: Text('Aucun rouleau disponible pour ce tissu.')),
        const SizedBox(height: 12),
        Align(
          alignment: Alignment.centerRight,
          child: FilledButton.icon(
              onPressed: _busy ? null : _submit, icon: const Icon(Icons.content_cut), label: const Text('Sortir vers la coupe')),
        ),
      ]),
    );
  }
}

// ---------------------------------------------------------------------
// Coupe : fin de coupe
// ---------------------------------------------------------------------
class CuttingCompleteScreen extends StatefulWidget {
  const CuttingCompleteScreen({super.key, required this.cuttingOrder});
  final Map<String, dynamic> cuttingOrder;
  @override
  State<CuttingCompleteScreen> createState() => _CuttingCompleteScreenState();
}

class _CuttingCompleteScreenState extends State<CuttingCompleteScreen> {
  List<Map<String, dynamic>> _links = [];
  List<Map<String, dynamic>> _sizes = [];
  List<Map<String, dynamic>> _warehouses = [];
  final Map<int, TextEditingController> _ret = {}, _end = {}, _cut = {};
  final _bundle = TextEditingController(text: '20');
  int? _returnWh, _chutesWh;
  String? _error;
  bool _busy = false;

  Map<String, dynamic> get co => widget.cuttingOrder;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      _warehouses = await RefCache.instance.rows('warehouses', reload: true);
      await RefCache.instance.rows('fabric-rolls', reload: true);
      await RefCache.instance.rows('size-grid-items');
      final l = await ApiClient.instance.get('/cutting-order-rolls', {'cutting_order_id': '${co['id']}'}) as Map<String, dynamic>;
      _links = (l['items'] as List).cast<Map<String, dynamic>>().where((x) => x['consumed_m'] == null).toList();
      final s = await ApiClient.instance.get('/cutting-order-sizes', {'cutting_order_id': '${co['id']}'}) as Map<String, dynamic>;
      _sizes = (s['items'] as List).cast<Map<String, dynamic>>();
      for (final x in _links) {
        _ret[x['roll_id'] as int] = TextEditingController(text: '0');
        _end[x['roll_id'] as int] = TextEditingController(text: '0');
      }
      for (final x in _sizes) {
        _cut[x['size_item_id'] as int] = TextEditingController(text: '${x['planned_qty']}');
      }
      final mag = _warehouses.where((w) => w['kind'] == 'MAGASIN');
      final chu = _warehouses.where((w) => w['kind'] == 'CHUTES');
      if (mag.isNotEmpty) _returnWh = mag.first['id'] as int;
      if (chu.isNotEmpty) _chutesWh = chu.first['id'] as int;
      if (mounted) setState(() {});
    } catch (e) {
      if (mounted) setState(() => _error = ApiClient.describe(e));
    }
  }

  Future<void> _submit() async {
    final rolls = <Map<String, dynamic>>[];
    for (final x in _links) {
      final id = x['roll_id'] as int;
      final r = _num(_ret[id]!.text) ?? -1, e = _num(_end[id]!.text) ?? -1;
      if (r < 0 || e < 0) {
        setState(() => _error = 'Métrages invalides');
        return;
      }
      rolls.add({'roll_id': id, 'returned_m': r, 'end_bit_m': e});
    }
    final sizes = <Map<String, dynamic>>[];
    for (final x in _sizes) {
      final q = int.tryParse(_cut[x['size_item_id']]!.text.trim());
      if (q == null || q < 0) {
        setState(() => _error = 'Quantités coupées invalides');
        return;
      }
      sizes.add({'size_item_id': x['size_item_id'], 'cut_qty': q});
    }
    setState(() => _busy = true);
    try {
      final res = await ApiClient.instance.write('POST', '/cutting-orders/${co['id']}/complete', {
        'rolls': rolls,
        'sizes': sizes,
        'return_warehouse_id': _returnWh,
        'chutes_warehouse_id': _chutesWh,
        'bundle_size': int.tryParse(_bundle.text.trim()) ?? 0,
      }, label: 'Fin de coupe ${co['number']}');
      if (!mounted) return;
      final y = res is Map ? res['yield'] as Map? : null;
      await _result(context, 'Coupe terminée', res, extra: [
        if (res is Map) '${res['bundles']} paquet(s) créés',
        if (y != null) ...[
          'Théorique ${y['theoretical_m']} m · consommé ${y['consumed_m']} m',
          'Efficience ${y['efficiency_pct']} % · ${y['consumption_per_piece_m']} m par pièce',
          'Bouts de rouleau : ${y['end_bit_pct']} %',
        ],
      ]);
      if (mounted) Navigator.pop(context);
    } catch (e) {
      setState(() => _error = ApiClient.describe(e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Widget _num2(TextEditingController c, String label) => SizedBox(
        width: 130,
        child: TextField(
            controller: c,
            keyboardType: const TextInputType.numberWithOptions(decimal: true),
            decoration: InputDecoration(labelText: label)),
      );

  @override
  Widget build(BuildContext context) {
    DropdownButtonFormField<int> wh(String label, int? v, String kind, ValueChanged<int?> f) => DropdownButtonFormField<int>(
          value: v,
          decoration: InputDecoration(labelText: label),
          items: [
            for (final w in _warehouses.where((w) => kind == '' || w['kind'] == kind))
              DropdownMenuItem(value: w['id'] as int, child: Text('${w['code']} — ${w['label']}')),
          ],
          onChanged: f,
        );
    return Scaffold(
      appBar: AppBar(title: Text('Fin de coupe ${co['number']}')),
      body: ListView(padding: const EdgeInsets.all(16), children: [
        Text('Rouleaux : métrage rendu au magasin et bout de rouleau (chute) ; le reste est consommé.',
            style: Theme.of(context).textTheme.bodyMedium),
        for (final x in _links)
          Card(
            child: Padding(
              padding: const EdgeInsets.all(8),
              child: Wrap(spacing: 12, crossAxisAlignment: WrapCrossAlignment.center, children: [
                SizedBox(
                    width: 200,
                    child: Text('${RefCache.instance.label('fabric-rolls', x['roll_id'], 'roll_number')} · sorti ${x['issued_m']} m')),
                _num2(_ret[x['roll_id']]!, 'Rendu (m)'),
                _num2(_end[x['roll_id']]!, 'Bout / chute (m)'),
              ]),
            ),
          ),
        const SizedBox(height: 12),
        Text('Pièces coupées par taille', style: Theme.of(context).textTheme.titleMedium),
        Wrap(spacing: 12, children: [
          for (final x in _sizes)
            SizedBox(
              width: 110,
              child: TextField(
                controller: _cut[x['size_item_id']],
                keyboardType: TextInputType.number,
                decoration: InputDecoration(labelText: RefCache.instance.label('size-grid-items', x['size_item_id'], 'size_code')),
              ),
            ),
        ]),
        const SizedBox(height: 12),
        Wrap(spacing: 16, runSpacing: 8, children: [
          SizedBox(width: 260, child: wh('Dépôt de retour', _returnWh, '', (v) => setState(() => _returnWh = v))),
          SizedBox(width: 260, child: wh('Dépôt des chutes', _chutesWh, 'CHUTES', (v) => setState(() => _chutesWh = v))),
          SizedBox(
            width: 180,
            child: TextField(
                controller: _bundle,
                keyboardType: TextInputType.number,
                decoration: const InputDecoration(labelText: 'Pièces par paquet (0 = 1 par taille)')),
          ),
        ]),
        _ErrorText(_error),
        Align(
          alignment: Alignment.centerRight,
          child: FilledButton.icon(
              onPressed: _busy ? null : _submit, icon: const Icon(Icons.check), label: const Text('Terminer la coupe')),
        ),
      ]),
    );
  }
}

// ---------------------------------------------------------------------
// Atelier : saisie par paquet (tablette + douchette)
// ---------------------------------------------------------------------
const stages = {
  'ENTREE_CHAINE': 'Entrée chaîne',
  'SORTIE_CHAINE': 'Sortie chaîne',
  'SORTIE_FINITION': 'Sortie finition',
  'CONTROLE_OK': 'Contrôle OK',
  'RETOUCHE': 'Retouche',
  'REBUT': 'Rebut',
};

class ProductionEventScreen extends StatefulWidget {
  const ProductionEventScreen({super.key});
  @override
  State<ProductionEventScreen> createState() => _ProductionEventScreenState();
}

class _ProductionEventScreenState extends State<ProductionEventScreen> {
  final _code = TextEditingController();
  final _qty = TextEditingController();
  final _notes = TextEditingController();
  final _focus = FocusNode();
  String _stage = 'ENTREE_CHAINE';
  int? _workstation;
  List<Map<String, dynamic>> _stations = [];
  final List<String> _log = [];
  String? _error;
  bool _busy = false;

  @override
  void initState() {
    super.initState();
    RefCache.instance.rows('workstations').then((w) {
      if (mounted) setState(() => _stations = w.where((x) => x['active'] != false).toList());
    });
  }

  Future<void> _submit() async {
    final code = _code.text.trim();
    if (code.isEmpty) return;
    final q = int.tryParse(_qty.text.trim());
    final now = TimeOfDay.now().format(context);
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final res = await ApiClient.instance.write('POST', '/production/events', {
        'bundle_code': code,
        'stage': _stage,
        if (q != null) 'quantity': q,
        if (_workstation != null) 'workstation_id': _workstation,
        if (_notes.text.trim().isNotEmpty) 'notes': _notes.text.trim(),
      }, label: '${stages[_stage]} $code');
      setState(() {
        _log.insert(0, '$now · $code · ${stages[_stage]} · '
            '${res is Map ? res['quantity'] : q ?? 'tout'} pcs${res == null ? ' (en attente)' : ''}');
        _code.clear();
        _qty.clear();
        _notes.clear();
      });
    } catch (e) {
      setState(() => _error = ApiClient.describe(e));
    } finally {
      if (mounted) setState(() => _busy = false);
      _focus.requestFocus();
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      body: ListView(padding: const EdgeInsets.all(16), children: [
        Wrap(spacing: 8, runSpacing: 8, children: [
          for (final e in stages.entries)
            ChoiceChip(label: Text(e.value), selected: _stage == e.key, onSelected: (_) => setState(() => _stage = e.key)),
        ]),
        const SizedBox(height: 12),
        Wrap(spacing: 16, runSpacing: 8, children: [
          SizedBox(
            width: 300,
            child: DropdownButtonFormField<int>(
              value: _workstation,
              decoration: const InputDecoration(labelText: 'Poste / chaîne'),
              items: [
                for (final w in _stations) DropdownMenuItem(value: w['id'] as int, child: Text('${w['code']} — ${w['label']}')),
              ],
              onChanged: (v) => setState(() => _workstation = v),
            ),
          ),
          SizedBox(
            width: 140,
            child: TextField(
                controller: _qty,
                keyboardType: TextInputType.number,
                decoration: const InputDecoration(labelText: 'Quantité (vide = tout)')),
          ),
          if (_stage == 'REBUT' || _stage == 'RETOUCHE')
            SizedBox(width: 300, child: TextField(controller: _notes, decoration: const InputDecoration(labelText: 'Défaut'))),
        ]),
        const SizedBox(height: 12),
        TextField(
          controller: _code,
          focusNode: _focus,
          autofocus: true,
          style: Theme.of(context).textTheme.headlineSmall,
          decoration: const InputDecoration(labelText: 'Code paquet (scanner)', prefixIcon: Icon(Icons.qr_code_scanner)),
          onSubmitted: (_) => _submit(),
        ),
        _ErrorText(_error),
        Align(
          alignment: Alignment.centerRight,
          child: FilledButton.icon(
              onPressed: _busy ? null : _submit, icon: const Icon(Icons.check), label: const Text('Enregistrer')),
        ),
        const Divider(),
        for (final l in _log.take(30)) Text(l),
      ]),
    );
  }
}

// ---------------------------------------------------------------------
// Colisage
// ---------------------------------------------------------------------
class PackScreen extends StatefulWidget {
  const PackScreen({super.key, required this.shipment});
  final Map<String, dynamic> shipment;
  @override
  State<PackScreen> createState() => _PackScreenState();
}

class _PackScreenState extends State<PackScreen> {
  List<Map<String, dynamic>> _orders = [];
  List<Map<String, dynamic>> _lines = [];
  int? _order;
  Map<String, dynamic>? _line;
  final _qty = TextEditingController();
  final _per = TextEditingController();
  final _gross = TextEditingController();
  final _net = TextEditingController();
  final _dims = TextEditingController();
  String? _error;
  bool _busy = false;

  @override
  void initState() {
    super.initState();
    _loadOrders();
  }

  Future<void> _loadOrders() async {
    try {
      final r = await ApiClient.instance.get('/customer-orders',
          {'customer_id': '${widget.shipment['customer_id']}', 'limit': '200'}) as Map<String, dynamic>;
      _orders = (r['items'] as List)
          .cast<Map<String, dynamic>>()
          .where((o) => ['CONFIRMEE', 'EN_PRODUCTION', 'EXPEDIEE'].contains(o['status']))
          .toList();
      if (mounted) setState(() {});
    } catch (e) {
      if (mounted) setState(() => _error = ApiClient.describe(e));
    }
  }

  Future<void> _loadLines(int order) async {
    final r = await ApiClient.instance.get('/customer-orders/$order/progress') as Map<String, dynamic>;
    setState(() {
      _order = order;
      _line = null;
      _lines = (r['items'] as List).cast<Map<String, dynamic>>();
    });
  }

  Future<void> _submit() async {
    final q = int.tryParse(_qty.text.trim()), p = int.tryParse(_per.text.trim());
    if (_line == null || q == null || q <= 0 || p == null || p <= 0) {
      setState(() => _error = 'Choisissez une ligne, la quantité et les pièces par carton');
      return;
    }
    setState(() => _busy = true);
    try {
      final res = await ApiClient.instance.write('POST', '/shipments/${widget.shipment['id']}/pack', {
        'order_line_id': _line!['order_line_id'],
        'quantity': q,
        'per_carton': p,
        if (_num(_gross.text) != null) 'gross_kg': _num(_gross.text),
        if (_num(_net.text) != null) 'net_kg': _num(_net.text),
        if (_dims.text.trim().isNotEmpty) 'dimensions_cm': _dims.text.trim(),
      }, label: 'Colisage ${widget.shipment['number']}');
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(
          content: Text(res is Map ? 'Cartons ${(res['cartons'] as List).join(', ')} ajoutés' : 'Mis en attente (hors ligne)')));
      _qty.clear();
    } catch (e) {
      setState(() => _error = ApiClient.describe(e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    Widget field(TextEditingController c, String l, {double w = 150}) => SizedBox(
        width: w,
        child: TextField(
            controller: c,
            keyboardType: const TextInputType.numberWithOptions(decimal: true),
            decoration: InputDecoration(labelText: l)));
    return Scaffold(
      appBar: AppBar(title: Text('Colisage ${widget.shipment['number']}')),
      body: ListView(padding: const EdgeInsets.all(16), children: [
        DropdownButtonFormField<int>(
          value: _order,
          decoration: const InputDecoration(labelText: 'Commande du client'),
          items: [
            for (final o in _orders)
              DropdownMenuItem(value: o['id'] as int, child: Text('${o['number']} · PO ${o['customer_po'] ?? '-'} · ${o['status']}')),
          ],
          onChanged: (v) => _loadLines(v!),
        ),
        const SizedBox(height: 8),
        for (final l in _lines)
          RadioListTile<int>(
            value: l['order_line_id'] as int,
            groupValue: _line?['order_line_id'] as int?,
            onChanged: (_) => setState(() {
              _line = l;
              final rest = (l['ok_qty'] as num).toInt() - (l['shipped_qty'] as num).toInt();
              _qty.text = '${rest > 0 ? rest : 0}';
            }),
            title: Text('${l['sku']}'),
            subtitle: Text('Commandé ${l['ordered_qty']} · contrôlé OK ${l['ok_qty']} · expédié ${l['shipped_qty']}'),
          ),
        Wrap(spacing: 16, runSpacing: 8, children: [
          field(_qty, 'Quantité'),
          field(_per, 'Pièces / carton'),
          field(_gross, 'Brut / carton (kg)'),
          field(_net, 'Net / carton (kg)'),
          SizedBox(width: 180, child: TextField(controller: _dims, decoration: const InputDecoration(labelText: 'Dimensions (cm)'))),
        ]),
        _ErrorText(_error),
        Align(
          alignment: Alignment.centerRight,
          child: FilledButton.icon(
              onPressed: _busy ? null : _submit, icon: const Icon(Icons.inventory), label: const Text('Ajouter les cartons')),
        ),
      ]),
    );
  }
}
