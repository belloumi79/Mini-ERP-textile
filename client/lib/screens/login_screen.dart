import 'package:flutter/material.dart';

import '../core/api_client.dart';

class LoginScreen extends StatefulWidget {
  const LoginScreen({super.key, required this.onLoggedIn});
  final VoidCallback onLoggedIn;
  @override
  State<LoginScreen> createState() => _LoginScreenState();
}

class _LoginScreenState extends State<LoginScreen> {
  final _user = TextEditingController();
  final _pass = TextEditingController();
  final _server = TextEditingController(text: ApiClient.instance.serverUrl);
  bool _busy = false;
  String? _error;

  Future<void> _login() async {
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await ApiClient.instance.setServerUrl(_server.text);
      await ApiClient.instance.login(_user.text.trim().toLowerCase(), _pass.text);
      widget.onLoggedIn();
    } catch (e) {
      setState(() => _error = ApiClient.describe(e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      body: Center(
        child: SingleChildScrollView(
          padding: const EdgeInsets.all(24),
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 380),
            child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
              Icon(Icons.precision_manufacturing, size: 56, color: Theme.of(context).colorScheme.primary),
              const SizedBox(height: 8),
              Text('Mini-ERP Textile', textAlign: TextAlign.center, style: Theme.of(context).textTheme.headlineSmall),
              const Text('Régime Loi 72 — totalement exportateur', textAlign: TextAlign.center),
              const SizedBox(height: 24),
              TextField(
                  controller: _user,
                  decoration: const InputDecoration(labelText: 'Identifiant', prefixIcon: Icon(Icons.person))),
              const SizedBox(height: 8),
              TextField(
                controller: _pass,
                obscureText: true,
                decoration: const InputDecoration(labelText: 'Mot de passe', prefixIcon: Icon(Icons.lock)),
                onSubmitted: (_) => _login(),
              ),
              const SizedBox(height: 8),
              ExpansionTile(
                tilePadding: EdgeInsets.zero,
                title: const Text('Serveur'),
                children: [
                  TextField(
                      controller: _server,
                      decoration: const InputDecoration(
                          labelText: 'Adresse du serveur', hintText: 'http://192.168.1.10:8080')),
                ],
              ),
              if (_error != null)
                Padding(
                  padding: const EdgeInsets.only(top: 8),
                  child: Text(_error!, style: TextStyle(color: Theme.of(context).colorScheme.error)),
                ),
              const SizedBox(height: 16),
              FilledButton(
                onPressed: _busy ? null : _login,
                child: _busy
                    ? const SizedBox(width: 18, height: 18, child: CircularProgressIndicator(strokeWidth: 2))
                    : const Text('Se connecter'),
              ),
            ]),
          ),
        ),
      ),
    );
  }
}
