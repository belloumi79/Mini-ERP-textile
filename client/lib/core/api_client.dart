import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:http/http.dart' as http;
import 'package:shared_preferences/shared_preferences.dart';

/// Erreur renvoyée par l'API (message déjà en français).
class ApiException implements Exception {
  ApiException(this.status, this.message, [this.detail]);
  final int status;
  final String message;
  final String? detail;
  @override
  String toString() => detail == null ? message : '$message ($detail)';
}

/// Écriture mise en attente pendant une coupure réseau.
class PendingWrite {
  PendingWrite(this.method, this.path, this.body, this.label);
  final String method;
  final String path;
  final Map<String, dynamic>? body;
  final String label;
}

/// Client REST unique : jetons JWT, rafraîchissement automatique,
/// détection de coupure LAN et file d'attente des écritures en mémoire.
class ApiClient {
  ApiClient._();
  static final ApiClient instance = ApiClient._();

  static const _storage = FlutterSecureStorage();
  static const _kServer = 'server_url';
  static const _kAccess = 'access_token';
  static const _kRefresh = 'refresh_token';

  String serverUrl = 'http://192.168.1.10:8080';
  String? _access;
  String? _refresh;
  Map<String, dynamic>? currentUser;

  final ValueNotifier<bool> online = ValueNotifier(true);
  final ValueNotifier<List<PendingWrite>> pending = ValueNotifier(const []);
  final StreamController<void> _loggedOut = StreamController.broadcast();
  Stream<void> get onLoggedOut => _loggedOut.stream;

  Timer? _probe;
  Future<bool>? _refreshing;
  final http.Client _http = http.Client();

  String get role => (currentUser?['role'] as String?) ?? '';
  bool hasRole(List<String> roles) => role == 'ADMIN' || roles.contains(role);

  Future<void> init() async {
    final prefs = await SharedPreferences.getInstance();
    serverUrl = prefs.getString(_kServer) ?? serverUrl;
    _access = await _storage.read(key: _kAccess);
    _refresh = await _storage.read(key: _kRefresh);
  }

  Future<void> setServerUrl(String url) async {
    serverUrl = url.trim().replaceAll(RegExp(r'/+$'), '');
    final prefs = await SharedPreferences.getInstance();
    await prefs.setString(_kServer, serverUrl);
  }

  Uri _uri(String path, [Map<String, String>? query]) =>
      Uri.parse('$serverUrl/api/v1$path').replace(queryParameters: query);

  Future<void> _saveTokens(Map<String, dynamic> r) async {
    _access = r['access_token'] as String?;
    _refresh = r['refresh_token'] as String?;
    currentUser = r['user'] as Map<String, dynamic>?;
    await _storage.write(key: _kAccess, value: _access);
    await _storage.write(key: _kRefresh, value: _refresh);
  }

  Future<void> _clearTokens() async {
    _access = null;
    _refresh = null;
    currentUser = null;
    await _storage.delete(key: _kAccess);
    await _storage.delete(key: _kRefresh);
  }

  /// Tente de restaurer la session enregistrée.
  Future<bool> restoreSession() async {
    if (_refresh == null) return false;
    try {
      if (!await _doRefresh()) return false;
      currentUser = await get('/auth/me') as Map<String, dynamic>;
      return true;
    } catch (_) {
      return false;
    }
  }

  Future<void> login(String username, String password) async {
    final res = await _send('POST', '/auth/login',
        body: {'username': username, 'password': password}, auth: false);
    await _saveTokens(res as Map<String, dynamic>);
  }

  Future<void> logout() async {
    try {
      await _send('POST', '/auth/logout', body: {'refresh_token': _refresh});
    } catch (_) {}
    await _clearTokens();
    pending.value = const [];
    _loggedOut.add(null);
  }

  Future<bool> _doRefresh() {
    return _refreshing ??= () async {
      try {
        if (_refresh == null) return false;
        final r = await _http
            .post(_uri('/auth/refresh'),
                headers: {'Content-Type': 'application/json'},
                body: jsonEncode({'refresh_token': _refresh}))
            .timeout(const Duration(seconds: 8));
        if (r.statusCode != 200) {
          await _clearTokens();
          return false;
        }
        await _saveTokens(jsonDecode(utf8.decode(r.bodyBytes)) as Map<String, dynamic>);
        return true;
      } finally {
        _refreshing = null;
      }
    }();
  }

  Future<dynamic> get(String path, [Map<String, String>? query]) =>
      _send('GET', path, query: query);

  /// Écriture : en cas de coupure réseau, l'opération est mise en file
  /// et rejouée automatiquement au retour de la connexion (renvoie null).
  Future<dynamic> write(String method, String path, Map<String, dynamic>? body,
      {String label = ''}) async {
    try {
      return await _send(method, path, body: body);
    } on _NetworkError {
      pending.value = [...pending.value, PendingWrite(method, path, body, label)];
      return null;
    }
  }

  Future<dynamic> _send(String method, String path,
      {Map<String, dynamic>? body, Map<String, String>? query, bool auth = true, bool retried = false}) async {
    final headers = <String, String>{'Content-Type': 'application/json'};
    if (auth && _access != null) headers['Authorization'] = 'Bearer $_access';
    final req = http.Request(method, _uri(path, query))..headers.addAll(headers);
    if (body != null) req.body = jsonEncode(body);

    http.Response r;
    try {
      r = await http.Response.fromStream(
          await _http.send(req).timeout(const Duration(seconds: 10)));
    } on SocketException {
      _goOffline();
      throw _NetworkError();
    } on TimeoutException {
      _goOffline();
      throw _NetworkError();
    } on http.ClientException {
      _goOffline();
      throw _NetworkError();
    }
    if (!online.value) _goOnline();

    if (r.statusCode == 401 && auth && !retried) {
      if (await _doRefresh()) {
        return _send(method, path, body: body, query: query, auth: auth, retried: true);
      }
      await _clearTokens();
      _loggedOut.add(null);
    }
    final text = utf8.decode(r.bodyBytes);
    final data = text.isEmpty ? null : jsonDecode(text);
    if (r.statusCode >= 400) {
      final m = data is Map ? data : const {};
      throw ApiException(r.statusCode, (m['message'] as String?) ?? 'Erreur ${r.statusCode}',
          m['detail'] as String?);
    }
    return data;
  }

  void _goOffline() {
    if (online.value) online.value = false;
    _probe ??= Timer.periodic(const Duration(seconds: 5), (_) => _checkHealth());
  }

  Future<void> _checkHealth() async {
    try {
      final r = await _http.get(_uri('/health')).timeout(const Duration(seconds: 4));
      if (r.statusCode == 200) _goOnline();
    } catch (_) {}
  }

  void _goOnline() {
    _probe?.cancel();
    _probe = null;
    online.value = true;
    _flush();
  }

  bool _flushing = false;
  Future<void> _flush() async {
    if (_flushing) return;
    _flushing = true;
    try {
      while (pending.value.isNotEmpty) {
        final w = pending.value.first;
        try {
          await _send(w.method, w.path, body: w.body);
        } on _NetworkError {
          return; // toujours hors ligne : on garde la file
        } catch (e) {
          debugPrint('Écriture en attente rejetée (${w.label}): $e');
        }
        pending.value = pending.value.sublist(1);
      }
    } finally {
      _flushing = false;
    }
  }

  /// Message lisible pour une erreur quelconque.
  static String describe(Object e) {
    if (e is ApiException) return e.toString();
    if (e is _NetworkError) return 'Serveur injoignable';
    return e.toString();
  }
}

class _NetworkError implements Exception {}
