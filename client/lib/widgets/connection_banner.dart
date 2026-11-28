import 'package:flutter/material.dart';

import '../core/api_client.dart';

/// Bandeau affiché quand le serveur LAN ne répond plus.
class ConnectionBanner extends StatelessWidget {
  const ConnectionBanner({super.key});

  @override
  Widget build(BuildContext context) {
    final api = ApiClient.instance;
    return ValueListenableBuilder<bool>(
      valueListenable: api.online,
      builder: (context, online, _) => ValueListenableBuilder<List<PendingWrite>>(
        valueListenable: api.pending,
        builder: (context, pending, _) {
          if (online && pending.isEmpty) return const SizedBox.shrink();
          final text = online
              ? 'Synchronisation de ${pending.length} opération(s)…'
              : 'Connexion perdue avec le serveur'
                  '${pending.isEmpty ? '' : ' — ${pending.length} opération(s) en attente'}';
          return Material(
            color: online ? Colors.blue.shade700 : Colors.red.shade700,
            child: SafeArea(
              bottom: false,
              child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
                child: Row(children: [
                  Icon(online ? Icons.sync : Icons.wifi_off, color: Colors.white, size: 18),
                  const SizedBox(width: 8),
                  Expanded(child: Text(text, style: const TextStyle(color: Colors.white))),
                ]),
              ),
            ),
          );
        },
      ),
    );
  }
}
