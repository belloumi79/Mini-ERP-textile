import 'package:flutter/material.dart';

import '../core/api_client.dart';
import '../core/resources.dart';
import '../widgets/connection_banner.dart';
import 'audit_screen.dart';
import 'resource_list_screen.dart';
import 'users_screen.dart';
import 'voucher_screen.dart';
import 'production_screens.dart';

class _Entry {
  const _Entry(this.title, this.icon, this.builder, {this.section});
  final String title;
  final IconData icon;
  final Widget Function() builder;
  final String? section; // titre de section affiché avant l'entrée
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
      'stock' => Icons.inventory_2,
      'stock/lots' => Icons.qr_code_2,
      'receipts' => Icons.move_to_inbox,
      'fabric-rolls' => Icons.view_stream,
      'inventories' => Icons.fact_check,
      'stock-movements' => Icons.swap_horiz,
      'customs/clearance' => Icons.balance,
      'waste-declarations' => Icons.recycling,
      'customer-orders' => Icons.receipt_long,
      'cutting-orders' => Icons.content_cut,
      'production/wip' => Icons.factory,
      'production/daily' => Icons.today,
      'shipments' => Icons.local_shipping,
      'production-events' => Icons.list_alt,
      'export-imputations' => Icons.account_balance,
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
    ResourceListScreen list(ResourceDef r) => ResourceListScreen(key: ValueKey(r.path), def: r, embedded: true);
    return [
      for (var i = 0; i < stockScreens.length; i++)
        _Entry(stockScreens[i].title, _iconFor(stockScreens[i].path), () => list(stockScreens[i]),
            section: i == 0 ? 'Magasin & douane' : null),
      if (api.hasRole(const ['MAGASINIER', 'CHEF_PRODUCTION', 'DIRECTION']))
        _Entry('Bon de sortie / retour', Icons.output, () => const VoucherScreen()),
      for (var i = 0; i < productionScreens.length; i++)
        _Entry(productionScreens[i].title, _iconFor(productionScreens[i].path), () => list(productionScreens[i]),
            section: i == 0 ? 'Production & expédition' : null),
      if (api.hasRole(const ['CHEF_PRODUCTION', 'DIRECTION']))
        _Entry('Saisie atelier (paquets)', Icons.qr_code_scanner, () => const ProductionEventScreen()),
      for (var i = 0; i < referentials.length; i++)
        _Entry(referentials[i].title, _iconFor(referentials[i].path), () => list(referentials[i]),
            section: i == 0 ? 'Référentiels' : null),
      if (api.hasRole(const ['DIRECTION']))
        _Entry('Journal d\'audit', Icons.history, () => const AuditScreen(), section: 'Administration'),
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
      for (var i = 0; i < entries.length; i++) ...[
        if (entries[i].section != null)
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 16, 16, 4),
            child: Text(entries[i].section!.toUpperCase(),
                style: Theme.of(context).textTheme.labelSmall?.copyWith(letterSpacing: 1.2)),
          ),
        ListTile(
          leading: Icon(entries[i].icon),
          title: Text(entries[i].title),
          selected: i == _index,
          onTap: () {
            setState(() => _index = i);
            if (!wide) Navigator.pop(context);
          },
        ),
      ],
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
