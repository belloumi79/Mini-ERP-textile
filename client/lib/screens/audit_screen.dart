import 'package:flutter/material.dart';

import '../core/api_client.dart';

/// Journal d'audit (Direction, Admin) : 200 dernières opérations.
class AuditScreen extends StatefulWidget {
  const AuditScreen({super.key});
  @override
  State<AuditScreen> createState() => _AuditScreenState();
}

class _AuditScreenState extends State<AuditScreen> {
  List<Map<String, dynamic>> _items = [];
  String? _error;
  final _table = TextEditingController();

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final q = {'limit': '200', if (_table.text.trim().isNotEmpty) 'table': _table.text.trim()};
      final r = await ApiClient.instance.get('/audit', q) as Map<String, dynamic>;
      if (mounted) {
        setState(() {
          _items = (r['items'] as List).cast<Map<String, dynamic>>();
          _error = null;
        });
      }
    } catch (e) {
      if (mounted) setState(() => _error = ApiClient.describe(e));
    }
  }

  @override
  Widget build(BuildContext context) {
    return Column(children: [
      Padding(
        padding: const EdgeInsets.all(12),
        child: Row(children: [
          Expanded(
            child: TextField(
              controller: _table,
              decoration: const InputDecoration(
                  labelText: 'Filtrer par table (ex. materials)', isDense: true, border: OutlineInputBorder()),
              onSubmitted: (_) => _load(),
            ),
          ),
          IconButton(onPressed: _load, icon: const Icon(Icons.refresh)),
        ]),
      ),
      Expanded(
        child: _error != null
            ? Center(child: Text(_error!))
            : ListView.builder(
                itemCount: _items.length,
                itemBuilder: (_, i) {
                  final a = _items[i];
                  final icon = switch (a['action']) {
                    'INSERT' => Icons.add_circle_outline,
                    'DELETE' => Icons.delete_outline,
                    _ => Icons.edit_outlined,
                  };
                  return ExpansionTile(
                    leading: Icon(icon),
                    title: Text('${a['table_name']} #${a['record_id']} — ${a['action']}'),
                    subtitle: Text('${a['username'] ?? 'système'} · ${a['changed_at']}'),
                    children: [
                      Padding(
                        padding: const EdgeInsets.all(12),
                        child: SelectableText('Avant : ${a['old_data']}\n\nAprès : ${a['new_data']}',
                            style: const TextStyle(fontFamily: 'monospace', fontSize: 12)),
                      ),
                    ],
                  );
                },
              ),
      ),
    ]);
  }
}
