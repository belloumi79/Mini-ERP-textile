import 'package:flutter/material.dart';

import '../core/api_client.dart';
import '../core/ref_cache.dart';

const voucherKinds = {
  'SORTIE_COUPE': 'Sortie vers la coupe',
  'SORTIE_ATELIER': 'Sortie vers l\'atelier',
  'RETOUR': 'Retour au magasin',
  'TRANSFERT': 'Transfert entre dépôts',
  'CHUTE': 'Envoi aux chutes',
  'CONSOMMATION': 'Consommation (fournitures)',
};

class _Line {
  Map<String, dynamic>? roll;
  int? materialId;
  final qty = TextEditingController();
}

/// Bon de sortie / retour / transfert multi-lignes.
/// Les rouleaux se saisissent par leur numéro (clavier ou douchette code-barres).
class VoucherScreen extends StatefulWidget {
  const VoucherScreen({super.key});
  @override
  State<VoucherScreen> createState() => _VoucherScreenState();
}

class _VoucherScreenState extends State<VoucherScreen> {
  String _kind = 'SORTIE_COUPE';
  int? _from, _to;
  final _notes = TextEditingController();
  final List<_Line> _lines = [_Line()];
  List<Map<String, dynamic>> _warehouses = [];
  List<Map<String, dynamic>> _materials = [];
  List<Map<String, dynamic>> _rolls = [];
  bool _busy = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _init();
  }

  Future<void> _init() async {
    try {
      _warehouses = await RefCache.instance.rows('warehouses', reload: true);
      _materials = (await RefCache.instance.rows('materials', reload: true))
          .where((m) => m['roll_tracked'] != true)
          .toList();
      if (mounted) setState(() {});
    } catch (e) {
      if (mounted) setState(() => _error = ApiClient.describe(e));
    }
  }

  Future<void> _loadRolls() async {
    if (_from == null) return;
    try {
      final r = await ApiClient.instance.get('/fabric-rolls', {'warehouse_id': '$_from', 'limit': '1000'})
          as Map<String, dynamic>;
      final items = (r['items'] as List).cast<Map<String, dynamic>>();
      if (mounted) setState(() => _rolls = items.where((x) => x['status'] != 'CONSOMME').toList());
    } catch (e) {
      if (mounted) setState(() => _error = ApiClient.describe(e));
    }
  }

  Future<void> _submit() async {
    final lines = <Map<String, dynamic>>[];
    for (final l in _lines) {
      final q = double.tryParse(l.qty.text.trim().replaceAll(',', '.'));
      if (l.roll != null) {
        lines.add({'roll_id': l.roll!['id'], if (q != null) 'quantity': q});
      } else if (l.materialId != null) {
        if (q == null || q <= 0) {
          setState(() => _error = 'Quantité positive obligatoire pour chaque matière');
          return;
        }
        lines.add({'material_id': l.materialId, 'quantity': q});
      }
    }
    if (_from == null || (_kind != 'CONSOMMATION' && _to == null) || lines.isEmpty) {
      setState(() => _error = 'Dépôts et au moins une ligne obligatoires');
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final res = await ApiClient.instance.write('POST', '/stock/vouchers', {
        'kind': _kind,
        'from_warehouse_id': _from,
        if (_kind != 'CONSOMMATION') 'to_warehouse_id': _to,
        if (_notes.text.trim().isNotEmpty) 'notes': _notes.text.trim(),
        'lines': lines,
      }, label: voucherKinds[_kind]!);
      if (!mounted) return;
      await showDialog<void>(
        context: context,
        builder: (c) => AlertDialog(
          title: Text(res == null ? 'Mis en attente (hors ligne)' : 'Bon ${res['voucher_number']} enregistré'),
          content: Text(res == null
              ? 'Le bon sera envoyé au retour de la connexion.'
              : '${(res['movements'] as List).length} mouvement(s) de stock créés.'),
          actions: [FilledButton(onPressed: () => Navigator.pop(c), child: const Text('OK'))],
        ),
      );
      setState(() {
        _lines
          ..clear()
          ..add(_Line());
        _notes.clear();
      });
      _loadRolls();
    } catch (e) {
      setState(() => _error = ApiClient.describe(e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Widget _warehouseField(String label, int? value, ValueChanged<int?> onChanged) => DropdownButtonFormField<int>(
        value: value,
        isExpanded: true,
        decoration: InputDecoration(labelText: label),
        items: [
          for (final w in _warehouses)
            DropdownMenuItem(value: w['id'] as int, child: Text('${w['code']} — ${w['label']} (${w['kind']})')),
        ],
        onChanged: onChanged,
      );

  Widget _lineRow(int i) {
    final l = _lines[i];
    final usedRolls = _lines.where((x) => x != l && x.roll != null).map((x) => x.roll!['id']).toSet();
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(8),
        child: Wrap(spacing: 12, runSpacing: 8, crossAxisAlignment: WrapCrossAlignment.center, children: [
          SizedBox(
            width: 220,
            child: Autocomplete<Map<String, dynamic>>(
              displayStringForOption: (r) => '${r['roll_number']}',
              optionsBuilder: (t) => _rolls.where((r) =>
                  !usedRolls.contains(r['id']) &&
                  '${r['roll_number']}'.toLowerCase().contains(t.text.trim().toLowerCase())),
              onSelected: (r) => setState(() {
                l.roll = r;
                l.materialId = null;
              }),
              fieldViewBuilder: (context, ctrl, focus, onSubmit) => TextField(
                controller: ctrl,
                focusNode: focus,
                decoration: const InputDecoration(labelText: 'Rouleau (n° ou scan)'),
                onSubmitted: (v) {
                  final match = _rolls.where((r) => '${r['roll_number']}' == v.trim());
                  if (match.isNotEmpty) setState(() => l.roll = match.first);
                },
              ),
            ),
          ),
          if (l.roll == null)
            SizedBox(
              width: 260,
              child: DropdownButtonFormField<int>(
                value: l.materialId,
                isExpanded: true,
                decoration: const InputDecoration(labelText: '… ou matière (hors rouleau)'),
                items: [
                  for (final m in _materials)
                    DropdownMenuItem(value: m['id'] as int, child: Text('${m['code']} — ${m['label']}')),
                ],
                onChanged: (v) => setState(() => l.materialId = v),
              ),
            )
          else
            Chip(
              label: Text('${l.roll!['roll_number']} · reste ${l.roll!['remaining_m']} · bain ${l.roll!['dye_lot'] ?? '-'}'),
              onDeleted: () => setState(() => l.roll = null),
            ),
          SizedBox(
            width: 160,
            child: TextField(
              controller: l.qty,
              keyboardType: const TextInputType.numberWithOptions(decimal: true),
              decoration: InputDecoration(
                labelText: l.roll == null
                    ? 'Quantité'
                    : (_kind == 'RETOUR' ? 'Métrage rendu' : 'Qté (vide = rouleau entier)'),
              ),
            ),
          ),
          IconButton(
            tooltip: 'Retirer la ligne',
            icon: const Icon(Icons.delete_outline),
            onPressed: _lines.length == 1 ? null : () => setState(() => _lines.removeAt(i)),
          ),
        ]),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      body: ListView(padding: const EdgeInsets.all(16), children: [
        Wrap(spacing: 16, runSpacing: 8, children: [
          SizedBox(
            width: 280,
            child: DropdownButtonFormField<String>(
              value: _kind,
              decoration: const InputDecoration(labelText: 'Type de bon'),
              items: [for (final e in voucherKinds.entries) DropdownMenuItem(value: e.key, child: Text(e.value))],
              onChanged: (v) => setState(() => _kind = v!),
            ),
          ),
          SizedBox(
            width: 320,
            child: _warehouseField('Depuis', _from, (v) {
              setState(() {
                _from = v;
                for (final l in _lines) {
                  l.roll = null;
                }
              });
              _loadRolls();
            }),
          ),
          if (_kind != 'CONSOMMATION')
            SizedBox(width: 320, child: _warehouseField('Vers', _to, (v) => setState(() => _to = v))),
        ]),
        const SizedBox(height: 12),
        if (_from != null) Text('${_rolls.length} rouleau(x) disponible(s) dans ce dépôt'),
        const SizedBox(height: 8),
        for (var i = 0; i < _lines.length; i++) _lineRow(i),
        Align(
          alignment: Alignment.centerLeft,
          child: TextButton.icon(
              onPressed: () => setState(() => _lines.add(_Line())), icon: const Icon(Icons.add), label: const Text('Ligne')),
        ),
        TextField(controller: _notes, decoration: const InputDecoration(labelText: 'Observation / référence')),
        if (_error != null)
          Padding(
            padding: const EdgeInsets.only(top: 8),
            child: Text(_error!, style: TextStyle(color: Theme.of(context).colorScheme.error)),
          ),
        const SizedBox(height: 16),
        Align(
          alignment: Alignment.centerRight,
          child: FilledButton.icon(
            onPressed: _busy ? null : _submit,
            icon: const Icon(Icons.check),
            label: const Text('Enregistrer le bon'),
          ),
        ),
      ]),
    );
  }
}
