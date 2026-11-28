import 'package:flutter/material.dart';

import '../core/api_client.dart';
import '../core/resources.dart';
import '../widgets/connection_banner.dart';
import 'audit_screen.dart';
import 'resource_list_screen.dart';
import 'users_screen.dart';

class _Entry {
  const _Entry(this.title, this.icon, this.builder);
  final String title;
  final IconData icon;
  final Widget Function() builder;
}

IconData _iconFor(String path) => switch (path) {
      'articles' => Icons.checkroom,
      'size-grids' => Icons.straighten,
      'colors' => Icons.palette,
      'materials' => Icons.texture,
      'customers' => Icons.public,
      'suppliers' => Icons.local_shipping,
      'seasons' => Icons.event,
      'article-families' => Icons.category,
      'warehouses' => Icons.warehouse,
      'workstations' => Icons.precision_manufacturing,
      'customs-files' => Icons.assured_workload,
      _ => Icons.list,
    };

/// Coque principale : menu latéral (bureau) ou tiroir (tablette / téléphone).
class HomeShell extends StatefulWidget {
  const HomeShell({super.key});
  @override
  State<HomeShell> createState() => _HomeShellState();
}

class _HomeShellState extends State<HomeShell> {
  int _index = 0;

  List<_Entry> get _entries {
    final api = ApiClient.instance;
    return [
      for (final r in referentials)
        _Entry(r.title, _iconFor(r.path), () => ResourceListScreen(key: ValueKey(r.path), def: r, embedded: true)),
      if (api.hasRole(const ['DIRECTION'])) _Entry('Journal d\'audit', Icons.history, () => const AuditScreen()),
      if (api.hasRole(const [])) _Entry('Utilisateurs', Icons.manage_accounts, () => const UsersScreen()),
    ];
  }

  @override
  Widget build(BuildContext context) {
    final entries = _entries;
    if (_index >= entries.length) _index = 0;
    final user = ApiClient.instance.currentUser;
    final wide = MediaQuery.sizeOf(context).width >= 1000;

    final menu = ListView(children: [
      DrawerHeader(
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, mainAxisAlignment: MainAxisAlignment.end, children: [
          const Text('Mini-ERP Textile', style: TextStyle(fontSize: 20, fontWeight: FontWeight.bold)),
          Text('${user?['full_name'] ?? ''}'),
          Text('${user?['role'] ?? ''}', style: Theme.of(context).textTheme.bodySmall),
        ]),
      ),
      for (var i = 0; i < entries.length; i++)
        ListTile(
          leading: Icon(entries[i].icon),
          title: Text(entries[i].title),
          selected: i == _index,
          onTap: () {
            setState(() => _index = i);
            if (!wide) Navigator.pop(context);
          },
        ),
      const Divider(),
      ListTile(
        leading: const Icon(Icons.logout),
        title: const Text('Déconnexion'),
        onTap: () => ApiClient.instance.logout(),
      ),
    ]);

    return Scaffold(
      appBar: AppBar(title: Text(entries[_index].title)),
      drawer: wide ? null : Drawer(child: menu),
      body: Column(children: [
        const ConnectionBanner(),
        Expanded(
          child: Row(children: [
            if (wide) SizedBox(width: 260, child: Material(elevation: 1, child: menu)),
            Expanded(child: entries[_index].builder()),
          ]),
        ),
      ]),
    );
  }
}
