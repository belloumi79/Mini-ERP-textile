import 'package:flutter/material.dart';

import '../core/api_client.dart';
import '../core/ref_cache.dart';
import '../core/resources.dart';

/// Formulaire de création / modification généré à partir d'un [ResourceDef].
/// Renvoie true si l'enregistrement a été fait (ou mis en attente).
Future<bool?> showResourceForm(BuildContext context, ResourceDef def,
    {Map<String, dynamic>? row, Map<String, Object> fixed = const {}}) {
  return showDialog<bool>(
    context: context,
    barrierDismissible: false,
    builder: (_) => _ResourceForm(def: def, row: row, fixed: fixed),
  );
}

class _ResourceForm extends StatefulWidget {
  const _ResourceForm({required this.def, this.row, required this.fixed});
  final ResourceDef def;
  final Map<String, dynamic>? row;
  final Map<String, Object> fixed;

  @override
  State<_ResourceForm> createState() => _ResourceFormState();
}

class _ResourceFormState extends State<_ResourceForm> {
  final _formKey = GlobalKey<FormState>();
  final Map<String, TextEditingController> _text = {};
  final Map<String, Object?> _values = {};
  final Map<String, List<Map<String, dynamic>>> _refs = {};
  bool _loading = true;
  bool _saving = false;
  String? _error;

  bool get _isEdit => widget.row != null;
  List<FieldDef> get _fields =>
      widget.def.fields.where((f) => f.editable && !widget.fixed.containsKey(f.name)).toList();

  @override
  void initState() {
    super.initState();
    for (final f in _fields) {
      final v = widget.row?[f.name];
      switch (f.type) {
        case FieldType.boolean:
          _values[f.name] = v ?? true;
        case FieldType.choice:
        case FieldType.reference:
          _values[f.name] = v;
        default:
          _text[f.name] = TextEditingController(text: v == null ? '' : '$v');
      }
    }
    _loadRefs();
  }

  Future<void> _loadRefs() async {
    try {
      for (final f in _fields.where((f) => f.type == FieldType.reference)) {
        _refs[f.name] = await RefCache.instance.rows(f.refPath!, reload: true);
      }
    } catch (e) {
      _error = ApiClient.describe(e);
    }
    if (mounted) setState(() => _loading = false);
  }

  @override
  void dispose() {
    for (final c in _text.values) {
      c.dispose();
    }
    super.dispose();
  }

  Future<void> _save() async {
    if (!_formKey.currentState!.validate()) return;
    final body = <String, dynamic>{...widget.fixed};
    for (final f in _fields) {
      body[f.name] = _text.containsKey(f.name) ? f.parse(_text[f.name]!.text) : _values[f.name];
    }
    setState(() {
      _saving = true;
      _error = null;
    });
    try {
      final api = ApiClient.instance;
      final res = _isEdit
          ? await api.write('PATCH', '/${widget.def.path}/${widget.row!['id']}', body,
              label: '${widget.def.title} (modif.)')
          : await api.write('POST', '/${widget.def.path}', body, label: widget.def.title);
      RefCache.instance.invalidate(widget.def.path);
      if (!mounted) return;
      if (res == null) {
        ScaffoldMessenger.of(context).showSnackBar(const SnackBar(
            content: Text('Hors ligne : enregistrement mis en attente, envoi automatique au retour du réseau')));
      }
      Navigator.pop(context, true);
    } catch (e) {
      setState(() {
        _saving = false;
        _error = ApiClient.describe(e);
      });
    }
  }

  Widget _field(FieldDef f) {
    switch (f.type) {
      case FieldType.boolean:
        return SwitchListTile(
          contentPadding: EdgeInsets.zero,
          title: Text(f.label),
          value: (_values[f.name] as bool?) ?? false,
          onChanged: (v) => setState(() => _values[f.name] = v),
        );
      case FieldType.choice:
        return DropdownButtonFormField<String>(
          value: _values[f.name] as String?,
          decoration: InputDecoration(labelText: f.label + (f.required ? ' *' : '')),
          items: [
            if (!f.required) const DropdownMenuItem<String>(value: null, child: Text('—')),
            for (final c in f.choices) DropdownMenuItem(value: c, child: Text(c)),
          ],
          validator: (v) => f.required && v == null ? 'Obligatoire' : null,
          onChanged: (v) => setState(() => _values[f.name] = v),
        );
      case FieldType.reference:
        final rows = _refs[f.name] ?? const [];
        final current = _values[f.name];
        final exists = rows.any((r) => r['id'] == current);
        return DropdownButtonFormField<int>(
          value: exists ? current as int? : null,
          isExpanded: true,
          decoration: InputDecoration(labelText: f.label + (f.required ? ' *' : '')),
          items: [
            if (!f.required) const DropdownMenuItem<int>(value: null, child: Text('—')),
            for (final r in rows)
              DropdownMenuItem<int>(
                value: r['id'] as int,
                child: Text('${r[f.refLabel] ?? r['id']}'
                    '${f.refLabel == 'code' && r['label'] != null ? ' — ${r['label']}' : ''}'),
              ),
          ],
          validator: (v) => f.required && v == null ? 'Obligatoire' : null,
          onChanged: (v) => setState(() => _values[f.name] = v),
        );
      case FieldType.date:
        return TextFormField(
          controller: _text[f.name],
          decoration: InputDecoration(
            labelText: f.label + (f.required ? ' *' : ''),
            hintText: 'AAAA-MM-JJ',
            suffixIcon: IconButton(
              icon: const Icon(Icons.calendar_month),
              onPressed: () async {
                final now = DateTime.now();
                final d = await showDatePicker(
                    context: context,
                    initialDate: DateTime.tryParse(_text[f.name]!.text) ?? now,
                    firstDate: DateTime(2000),
                    lastDate: DateTime(2100));
                if (d != null) _text[f.name]!.text = d.toIso8601String().substring(0, 10);
              },
            ),
          ),
          validator: (v) => f.validate(v ?? ''),
        );
      default:
        return TextFormField(
          controller: _text[f.name],
          decoration: InputDecoration(labelText: f.label + (f.required ? ' *' : '')),
          keyboardType: f.type == FieldType.text
              ? TextInputType.text
              : const TextInputType.numberWithOptions(decimal: true),
          maxLines: f.name == 'notes' || f.name == 'description' || f.name == 'address' ? 3 : 1,
          validator: (v) => f.validate(v ?? ''),
        );
    }
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      title: Text('${_isEdit ? 'Modifier' : 'Nouveau'} — ${widget.def.title}'),
      content: SizedBox(
        width: 480,
        child: _loading
            ? const SizedBox(height: 120, child: Center(child: CircularProgressIndicator()))
            : Form(
                key: _formKey,
                child: SingleChildScrollView(
                  child: Column(mainAxisSize: MainAxisSize.min, children: [
                    for (final f in _fields)
                      Padding(padding: const EdgeInsets.only(bottom: 8), child: _field(f)),
                    if (_error != null)
                      Text(_error!, style: TextStyle(color: Theme.of(context).colorScheme.error)),
                  ]),
                ),
              ),
      ),
      actions: [
        TextButton(onPressed: _saving ? null : () => Navigator.pop(context, false), child: const Text('Annuler')),
        FilledButton(
          onPressed: _saving || _loading ? null : _save,
          child: _saving
              ? const SizedBox(width: 16, height: 16, child: CircularProgressIndicator(strokeWidth: 2))
              : const Text('Enregistrer'),
        ),
      ],
    );
  }
}
