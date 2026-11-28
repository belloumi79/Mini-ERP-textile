import 'api_client.dart';

/// Cache des listes de référence (id -> libellé) pour les listes déroulantes.
class RefCache {
  RefCache._();
  static final RefCache instance = RefCache._();

  final Map<String, List<Map<String, dynamic>>> _rows = {};

  Future<List<Map<String, dynamic>>> rows(String path, {bool reload = false}) async {
    if (!reload && _rows.containsKey(path)) return _rows[path]!;
    final res = await ApiClient.instance.get('/$path', {'limit': '1000'});
    final items = ((res as Map<String, dynamic>)['items'] as List).cast<Map<String, dynamic>>();
    _rows[path] = items;
    return items;
  }

  String label(String path, Object? id, String field) {
    if (id == null) return '';
    final list = _rows[path];
    if (list == null) return '#$id';
    for (final r in list) {
      if (r['id'] == id) return '${r[field] ?? '#$id'}';
    }
    return '#$id';
  }

  void invalidate(String path) => _rows.remove(path);
}
