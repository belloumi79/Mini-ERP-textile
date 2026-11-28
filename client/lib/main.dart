import 'dart:async';

import 'package:flutter/material.dart';

import 'core/api_client.dart';
import 'screens/home_shell.dart';
import 'screens/login_screen.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  await ApiClient.instance.init();
  runApp(const TextileErpApp());
}

class TextileErpApp extends StatefulWidget {
  const TextileErpApp({super.key});
  @override
  State<TextileErpApp> createState() => _TextileErpAppState();
}

class _TextileErpAppState extends State<TextileErpApp> {
  bool? _loggedIn; // null = vérification en cours
  StreamSubscription<void>? _sub;

  @override
  void initState() {
    super.initState();
    _sub = ApiClient.instance.onLoggedOut.listen((_) {
      if (mounted) setState(() => _loggedIn = false);
    });
    ApiClient.instance.restoreSession().then((ok) {
      if (mounted) setState(() => _loggedIn = ok);
    });
  }

  @override
  void dispose() {
    _sub?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'Mini-ERP Textile',
      debugShowCheckedModeBanner: false,
      theme: ThemeData(colorSchemeSeed: const Color(0xFF1F4E79), useMaterial3: true),
      home: switch (_loggedIn) {
        null => const Scaffold(body: Center(child: CircularProgressIndicator())),
        true => const HomeShell(),
        false => LoginScreen(onLoggedIn: () => setState(() => _loggedIn = true)),
      },
    );
  }
}
