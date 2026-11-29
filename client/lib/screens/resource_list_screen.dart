import 'dart:async';

import 'package:flutter/material.dart';

import '../core/api_client.dart';
import '../core/ref_cache.dart';
import '../core/resources.dart';
import 'article_matrix_screen.dart';
import 'resource_form.dart';
import 'row_screens.dart';

/// Liste générique avec recherche, création, modification, suppression
/// et accès aux sous-écrans (tailles d'une grille, BOM d'un article…).
class ResourceListScreen extends StatefulWidget {
  const ResourceListScreen({super.key, required this.def, this.parent, this.parentLabel, this.embedded = false});
  final ResourceDef def;
  final Map<String, Object>? parent; // filtre parent, ex. {'grid_id': 3}
  final String? parentLabel;
  final bool embedded; // affiché dans le shell (pas d'AppBar propre)

  @override
  State<ResourceListScreen> createState() => _ResourceListScreenState();
}

class _ResourceListScreenState extends State<ResourceListScreen> {
  final _search = TextEditingController();
  Timer? _debounce;
  List<Map<String, dynamic>> _rows = [];
  int _total = 0;
  bool _loading = true;
  String? _error;

  ResourceDef get def => widget.def;
  bool get _canWrite => !def.readOnly && ApiClient.instance.hasRole(def.writeRoles);
  List<FieldDef> get _cols =>
      def.fields.where((f) => f.inList && !(widget.parent?.containsKey(f.name) ?? false)).toList();

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void didUpdateWidget(ResourceListScreen old) {
    super.didUpdateWidget(old);
    if (old.def.path != def.path) {
      _search.clear();
      _load();
    }
  }

  @override
  void dispose() {
    _debounce?.cancel();
    _search.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      // charge les libellés des références affichées
      for (final f in _cols.where((f) => f.type == FieldType.reference)) {
        await RefCache.instance.rows(f.refPath!);
      }
      final query = <String, String>{'limit': '500'};
      if (_search.text.trim().isNotEmpty) query['q'] = _search.text.trim();
      widget.parent?.forEach((k, v) => query[k] = '$v');
      final res = await ApiClient.instance.get('/${def.path}', query) as Map<String, dynamic>;
      if (!mounted) return;
      setState(() {
        _rows = ((res['items'] ?? res['lines']) as List).cast<Map<String, dynamic>>();
        _total = (res['total'] as num?)?.toInt() ?? _rows.length;
        _loading = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _error = ApiClient.describe(e);
        _loading = false;
      });
    }
  }

  String _cell(FieldDef f, Map<String, dynamic> row) {
    final v = row[f.name];
    if (v == null) return '';
    switch (f.type) {
      case FieldType.boolean:
        return v == true ? 'Oui' : 'Non';
      case FieldType.reference:
        return RefCache.instance.label(f.refPath!, v, f.refLabel);
      default:
        return '$v';
    }
  }

  String _rowTitle(Map<String, dynamic> row) {
    for (final k in const ['code', 'number', 'roll_number', 'file_number', 'size_code', 'sku']) {
      if (row[k] != null) return '${row[k]}';
    }
    return '#${row['id']}';
  }

  Future<void> _runAction(RowAction a, Map<String, dynamic> row) async {
    if (a.kind == ActionKind.screen) {
      final builder = rowScreens[a.suffix];
      if (builder == null) return;
      await Navigator.of(context).push(MaterialPageRoute(builder: (_) => builder(row)));
      RefCache.instance.invalidate(def.path);
      _load();
      return;
    }
    if (a.kind == ActionKind.list) {
      Navigator.of(context).push(MaterialPageRoute(
        builder: (_) => ResourceListScreen(
          def: ResourceDef('${def.path}/${row['id']}/${a.suffix}', a.label, a.fields, readOnly: true),
          parentLabel: _rowTitle(row),
        ),
      ));
      return;
    }
    if (a.kind == ActionKind.info) {
      try {
        final res = await ApiClient.instance.get('/${def.path}/${row['id']}/${a.suffix}') as Map<String, dynamic>;
        if (!mounted) return;
        await showDialog<void>(
          context: context,
          builder: (c) => AlertDialog(
            title: Text('${a.label} — ${_rowTitle(row)}'),
            content: SingleChildScrollView(
              child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                for (final e in res.entries.where((e) => e.value != null && e.value is! Map && e.value is! List))
                  Text('${e.key} : ${e.value}'),
              ]),
            ),
            actions: [FilledButton(onPressed: () => Navigator.pop(c), child: const Text('OK'))],
          ),
        );
      } catch (e) {
        if (mounted) ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(ApiClient.describe(e))));
      }
      return;
    }
    if (a.suffix == 'history') {
      Navigator.of(context).push(MaterialPageRoute(
        builder: (_) => ResourceListScreen(
          def: ResourceDef('${def.path}/${row['id']}/history', 'Historique', const [
            FieldDef('movement_date', 'Date'),
            FieldDef('kind', 'Type'),
            FieldDef('quantity', 'Quantité', type: FieldType.decimal),
            FieldDef('from', 'De'),
            FieldDef('to', 'Vers'),
            FieldDef('voucher_number', 'N° bon'),
            FieldDef('username', 'Par'),
          ], readOnly: true),
          parentLabel: _rowTitle(row),
        ),
      ));
      return;
    }
    if (a.confirm != null) {
      final ok = await showDialog<bool>(
        context: context,
        builder: (c) => AlertDialog(
          title: Text(a.label),
          content: Text(a.confirm!),
          actions: [
            TextButton(onPressed: () => Navigator.pop(c, false), child: const Text('Annuler')),
            FilledButton(onPressed: () => Navigator.pop(c, true), child: const Text('Confirmer')),
          ],
        ),
      );
      if (ok != true) return;
    }
    try {
      final res = await ApiClient.instance.write('POST', '/${def.path}/${row['id']}/${a.suffix}', null, label: a.label);
      if (!mounted) return;
      final notes = <String>[];
      if (res is Map) {
        for (final w in (res['warnings'] as List? ?? const [])) {
          if (w is Map) {
            notes.add('${w['roll_number'] != null ? 'Rouleau ${w['roll_number']} : ' : ''}${w['message']}');
          } else {
            notes.add('$w');
          }
        }
        for (final m in (res['imputations'] as List? ?? const [])) {
          final x = m as Map;
          notes.add('${x['material']} : ${x['quantity']} → ${x['file_number'] ?? 'hors dossier'}');
        }
        if (res['sizes'] != null) notes.add('${res['sizes']} taille(s) reprises de la commande');
        for (final x in (res['adjustments'] as List? ?? const [])) {
          final m = x as Map;
          notes.add('${m['roll_number'] ?? m['material']} : ${m['theoretical']} → ${m['counted']} (écart ${m['difference']})');
        }
        if (res['lines'] != null) notes.add('${res['lines']} ligne(s) à compter');
      }
      await showDialog<void>(
        context: context,
        builder: (c) => AlertDialog(
          title: Text(res == null ? 'Mis en attente (hors ligne)' : 'Terminé'),
          content: SingleChildScrollView(child: Text(notes.isEmpty ? a.label : notes.join('\n'))),
          actions: [FilledButton(onPressed: () => Navigator.pop(c), child: const Text('OK'))],
        ),
      );
      RefCache.instance.invalidate(def.path);
      _load();
    } catch (e) {
      if (mounted) ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(ApiClient.describe(e))));
    }
  }

  Future<void> _edit([Map<String, dynamic>? row]) async {
    if (!_canWrite) return;
    final ok = await showResourceForm(context, def, row: row, fixed: widget.parent ?? const {});
    if (ok == true) _load();
  }

  Future<void> _delete(Map<String, dynamic> row) async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (c) => AlertDialog(
        title: const Text('Supprimer ?'),
        content: Text('${def.title} : ${_rowTitle(row)}\nCette action est enregistrée dans le journal d\'audit.'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(c, false), child: const Text('Annuler')),
          FilledButton(onPressed: () => Navigator.pop(c, true), child: const Text('Supprimer')),
        ],
      ),
    );
    if (ok != true) return;
    try {
      await ApiClient.instance.write('DELETE', '/${def.path}/${row['id']}', null, label: 'Suppression ${def.title}');
      RefCache.instance.invalidate(def.path);
      _load();
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(ApiClient.describe(e))));
      }
    }
  }

  void _openChild(ResourceDef child, Map<String, dynamic> row) {
    Navigator.of(context).push(MaterialPageRoute(
      builder: (_) => ResourceListScreen(
        def: child,
        parent: {child.filterField!: row['id'] as int},
        parentLabel: '${def.title} ${_rowTitle(row)}',
      ),
    ));
  }

  Widget _rowMenu(Map<String, dynamic> row) {
    final children = childScreens[def.path] ?? const [];
    final actions = def.actions
        .where((a) =>
            a.visibleFor(row) &&
            (a.roles.isEmpty || ApiClient.instance.hasRole(a.roles)))
        .toList();
    if (row['id'] == null || (children.isEmpty && actions.isEmpty && !_canWrite && def.path != 'articles')) {
      return const SizedBox.shrink();
    }
    return PopupMenuButton<String>(
      onSelected: (v) {
        if (v == 'edit') _edit(row);
        if (v == 'delete') _delete(row);
        if (v == 'matrix') {
          Navigator.of(context).push(MaterialPageRoute(
              builder: (_) => ArticleMatrixScreen(articleId: row['id'] as int, title: _rowTitle(row))));
        }
        for (final c in children) {
          if (v == c.path) _openChild(c, row);
        }
        for (final a in actions) {
          if (v == 'action:${a.suffix}') _runAction(a, row);
        }
      },
      itemBuilder: (_) => [
        if (def.path == 'articles')
          const PopupMenuItem(value: 'matrix', child: Text('Matrice coloris × tailles')),
        for (final a in actions) PopupMenuItem(value: 'action:${a.suffix}', child: Text(a.label)),
        for (final c in children) PopupMenuItem(value: c.path, child: Text(c.title)),
        if (_canWrite) const PopupMenuItem(value: 'edit', child: Text('Modifier')),
        if (_canWrite && def.canDelete) const PopupMenuItem(value: 'delete', child: Text('Supprimer')),
      ],
    );
  }

  Widget _body(BuildContext context) {
    if (_loading) return const Center(child: CircularProgressIndicator());
    if (_error != null) {
      return Center(
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          Text(_error!),
          const SizedBox(height: 8),
          OutlinedButton(onPressed: _load, child: const Text('Réessayer')),
        ]),
      );
    }
    if (_rows.isEmpty) return const Center(child: Text('Aucun enregistrement'));

    final wide = MediaQuery.sizeOf(context).width > 800;
    if (!wide) {
      final cols = _cols;
      return ListView.separated(
        itemCount: _rows.length,
        separatorBuilder: (_, __) => const Divider(height: 1),
        itemBuilder: (_, i) {
          final r = _rows[i];
          return ListTile(
            title: Text(cols.isEmpty ? _rowTitle(r) : _cell(cols.first, r)),
            subtitle: Text(cols.skip(1).take(3).map((f) => _cell(f, r)).where((s) => s.isNotEmpty).join(' · ')),
            trailing: _rowMenu(r),
            onTap: () => _edit(r),
          );
        },
      );
    }
    return SingleChildScrollView(
      child: SingleChildScrollView(
        scrollDirection: Axis.horizontal,
        child: DataTable(
          showCheckboxColumn: false,
          columns: [for (final f in _cols) DataColumn(label: Text(f.label)), const DataColumn(label: Text(''))],
          rows: [
            for (final r in _rows)
              DataRow(
                onSelectChanged: (_) => _edit(r),
                cells: [for (final f in _cols) DataCell(Text(_cell(f, r))), DataCell(_rowMenu(r))],
              ),
          ],
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final content = Column(children: [
      Padding(
        padding: const EdgeInsets.fromLTRB(16, 12, 16, 4),
        child: Row(children: [
          Expanded(
            child: TextField(
              controller: _search,
              decoration: const InputDecoration(
                  prefixIcon: Icon(Icons.search), hintText: 'Rechercher…', isDense: true, border: OutlineInputBorder()),
              onChanged: (_) {
                _debounce?.cancel();
                _debounce = Timer(const Duration(milliseconds: 350), _load);
              },
            ),
          ),
          const SizedBox(width: 12),
          Text('$_total ligne(s)'),
          IconButton(onPressed: _load, icon: const Icon(Icons.refresh), tooltip: 'Actualiser'),
        ]),
      ),
      Expanded(child: _body(context)),
    ]);

    final fab = _canWrite
        ? FloatingActionButton.extended(
            onPressed: () => _edit(), icon: const Icon(Icons.add), label: const Text('Nouveau'))
        : null;

    if (widget.embedded) {
      return Scaffold(body: content, floatingActionButton: fab);
    }
    return Scaffold(
      appBar: AppBar(title: Text(widget.parentLabel == null ? def.title : '${def.title} — ${widget.parentLabel}')),
      body: content,
      floatingActionButton: fab,
    );
  }
}
