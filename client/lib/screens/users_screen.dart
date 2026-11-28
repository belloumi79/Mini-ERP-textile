import 'package:flutter/material.dart';

import '../core/api_client.dart';

const roleLabels = {
  'ADMIN': 'Admin IT',
  'DIRECTION': 'Direction',
  'MAGASINIER': 'Magasinier',
  'CHEF_PRODUCTION': 'Chef coupe / production',
  'TRANSIT': 'Transit / douane',
};

/// Gestion des comptes nominatifs (rôle ADMIN).
class UsersScreen extends StatefulWidget {
  const UsersScreen({super.key});
  @override
  State<UsersScreen> createState() => _UsersScreenState();
}

class _UsersScreenState extends State<UsersScreen> {
  List<Map<String, dynamic>> _users = [];
  String? _error;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final r = await ApiClient.instance.get('/users') as Map<String, dynamic>;
      if (mounted) setState(() => _users = (r['items'] as List).cast<Map<String, dynamic>>());
    } catch (e) {
      if (mounted) setState(() => _error = ApiClient.describe(e));
    }
  }

  Future<void> _form([Map<String, dynamic>? u]) async {
    final username = TextEditingController(text: u?['username'] as String? ?? '');
    final fullName = TextEditingController(text: u?['full_name'] as String? ?? '');
    final password = TextEditingController();
    String role = u?['role'] as String? ?? 'MAGASINIER';
    bool active = u?['active'] as bool? ?? true;
    String? err;
    await showDialog<void>(
      context: context,
      builder: (c) => StatefulBuilder(
        builder: (c, set) => AlertDialog(
          title: Text(u == null ? 'Nouvel utilisateur' : 'Modifier ${u['username']}'),
          content: SizedBox(
            width: 420,
            child: Column(mainAxisSize: MainAxisSize.min, children: [
              if (u == null)
                TextField(controller: username, decoration: const InputDecoration(labelText: 'Identifiant (minuscules)')),
              TextField(controller: fullName, decoration: const InputDecoration(labelText: 'Nom complet')),
              DropdownButtonFormField<String>(
                value: role,
                decoration: const InputDecoration(labelText: 'Rôle'),
                items: [for (final e in roleLabels.entries) DropdownMenuItem(value: e.key, child: Text(e.value))],
                onChanged: (v) => set(() => role = v!),
              ),
              TextField(
                controller: password,
                obscureText: true,
                decoration: InputDecoration(
                    labelText: u == null ? 'Mot de passe (8 car. min.)' : 'Nouveau mot de passe (laisser vide)'),
              ),
              if (u != null)
                SwitchListTile(
                    contentPadding: EdgeInsets.zero,
                    title: const Text('Compte actif'),
                    value: active,
                    onChanged: (v) => set(() => active = v)),
              if (err != null) Text(err!, style: const TextStyle(color: Colors.red)),
            ]),
          ),
          actions: [
            TextButton(onPressed: () => Navigator.pop(c), child: const Text('Annuler')),
            FilledButton(
              onPressed: () async {
                final api = ApiClient.instance;
                try {
                  if (u == null) {
                    await api.write('POST', '/users', {
                      'username': username.text.trim(),
                      'full_name': fullName.text.trim(),
                      'role': role,
                      'password': password.text,
                    });
                  } else {
                    await api.write('PATCH', '/users/${u['id']}',
                        {'full_name': fullName.text.trim(), 'role': role, 'active': active});
                    if (password.text.isNotEmpty) {
                      await api.write('POST', '/users/${u['id']}/reset-password', {'password': password.text});
                    }
                  }
                  if (c.mounted) Navigator.pop(c);
                } catch (e) {
                  set(() => err = ApiClient.describe(e));
                }
              },
              child: const Text('Enregistrer'),
            ),
          ],
        ),
      ),
    );
    _load();
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      body: _error != null
          ? Center(child: Text(_error!))
          : ListView(children: [
              for (final u in _users)
                ListTile(
                  leading: Icon(u['active'] == true ? Icons.person : Icons.person_off),
                  title: Text('${u['full_name']} (${u['username']})'),
                  subtitle: Text(roleLabels[u['role']] ?? '${u['role']}'),
                  onTap: () => _form(u),
                ),
            ]),
      floatingActionButton: FloatingActionButton.extended(
          onPressed: () => _form(), icon: const Icon(Icons.person_add), label: const Text('Utilisateur')),
    );
  }
}
