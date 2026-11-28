import 'package:flutter/material.dart';

import '../core/api_client.dart';

/// Grille coloris × tailles d'un article, avec génération des SKU manquants.
class ArticleMatrixScreen extends StatefulWidget {
  const ArticleMatrixScreen({super.key, required this.articleId, required this.title});
  final int articleId;
  final String title;

  @override
  State<ArticleMatrixScreen> createState() => _ArticleMatrixScreenState();
}

class _ArticleMatrixScreenState extends State<ArticleMatrixScreen> {
  Map<String, dynamic>? _data;
  String? _error;
  bool _busy = false;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final d = await ApiClient.instance.get('/articles/${widget.articleId}/matrix') as Map<String, dynamic>;
      if (mounted) setState(() => _data = d);
    } catch (e) {
      if (mounted) setState(() => _error = ApiClient.describe(e));
    }
  }

  Future<void> _generate() async {
    setState(() => _busy = true);
    try {
      final r = await ApiClient.instance.write('POST', '/articles/${widget.articleId}/variants/generate', null,
          label: 'Génération SKU');
      if (mounted && r is Map) {
        ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text('${r['created']} variante(s) créée(s)')));
      }
      await _load();
    } catch (e) {
      if (mounted) ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(ApiClient.describe(e))));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final canWrite = ApiClient.instance.hasRole(const ['DIRECTION', 'CHEF_PRODUCTION']);
    Widget body;
    if (_error != null) {
      body = Center(child: Text(_error!));
    } else if (_data == null) {
      body = const Center(child: CircularProgressIndicator());
    } else {
      final sizes = (_data!['sizes'] as List).cast<Map<String, dynamic>>();
      final colors = (_data!['colors'] as List).cast<Map<String, dynamic>>();
      final variants = (_data!['variants'] as List).cast<Map<String, dynamic>>();
      String? sku(int colorId, int sizeId) {
        for (final v in variants) {
          if (v['color_id'] == colorId && v['size_item_id'] == sizeId) return v['sku'] as String?;
        }
        return null;
      }

      body = colors.isEmpty || sizes.isEmpty
          ? const Center(child: Text('Ajoutez des coloris à l\'article et des tailles à sa grille.'))
          : SingleChildScrollView(
              scrollDirection: Axis.horizontal,
              child: SingleChildScrollView(
                child: DataTable(
                  columns: [
                    const DataColumn(label: Text('Coloris')),
                    for (final s in sizes) DataColumn(label: Text('${s['size_code']}')),
                  ],
                  rows: [
                    for (final c in colors)
                      DataRow(cells: [
                        DataCell(Text('${c['code']} — ${c['label']}')),
                        for (final s in sizes)
                          DataCell(Builder(builder: (_) {
                            final k = sku(c['id'] as int, s['id'] as int);
                            return k == null
                                ? const Icon(Icons.remove_circle_outline, color: Colors.orange, size: 18)
                                : Tooltip(message: k, child: const Icon(Icons.check_circle, color: Colors.green, size: 18));
                          })),
                      ]),
                  ],
                ),
              ),
            );
    }
    return Scaffold(
      appBar: AppBar(title: Text('Matrice — ${widget.title}')),
      body: body,
      floatingActionButton: canWrite
          ? FloatingActionButton.extended(
              onPressed: _busy ? null : _generate,
              icon: const Icon(Icons.auto_awesome),
              label: const Text('Générer les SKU'))
          : null,
    );
  }
}
