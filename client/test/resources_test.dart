import 'package:flutter_test/flutter_test.dart';
import 'package:textile_erp/core/resources.dart';

void main() {
  test('les champs numériques acceptent la virgule et rejettent le texte', () {
    const f = FieldDef('consumption', 'Conso', type: FieldType.decimal, required: true);
    expect(f.parse('1,65'), 1.65);
    expect(f.validate(''), 'Obligatoire');
    expect(f.validate('abc'), isNotNull);
    expect(f.validate('2.5'), isNull);
  });

  test('les dates suivent le format AAAA-MM-JJ', () {
    const f = FieldDef('d', 'Date', type: FieldType.date);
    expect(f.validate('2026-11-28'), isNull);
    expect(f.validate('28/11/2026'), isNotNull);
    expect(f.parse(''), isNull);
  });

  test('chaque sous-écran a un champ parent', () {
    for (final list in childScreens.values) {
      for (final c in list) {
        expect(c.filterField, isNotNull);
        expect(c.fields.any((f) => f.name == c.filterField), isTrue);
      }
    }
  });

  test('les codes de référentiel sont uniques', () {
    final paths = referentials.map((r) => r.path).toList();
    expect(paths.toSet().length, paths.length);
  });
}
