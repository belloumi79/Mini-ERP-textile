import 'package:flutter/material.dart';

import 'production_screens.dart';

/// Écrans métier ouverts depuis le menu d'une ligne (RowAction de type screen).
final Map<String, Widget Function(Map<String, dynamic> row)> rowScreens = {
  'order-matrix': (row) => OrderMatrixScreen(order: row),
  'cutting-start': (row) => CuttingRollsScreen(cuttingOrder: row, start: true),
  'cutting-add': (row) => CuttingRollsScreen(cuttingOrder: row, start: false),
  'cutting-complete': (row) => CuttingCompleteScreen(cuttingOrder: row),
  'pack': (row) => PackScreen(shipment: row),
};
