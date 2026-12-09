/*
 * *****************************************************************************
 * Copyright (C) 2019-2026 Chrystian Huot <chrystian.huot@saubeo.solutions>
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program.  If not, see <http://www.gnu.org/licenses/>
 * ****************************************************************************
 */

// rdio-admin-units: units of one system picked from a dropdown, added, deleted and
// drag-sorted on the same scaffold as the sites section, with the per-level save bar

import { getAdminContext } from '../../application/admin-context.js';
import { unitErrors } from '../../domain/systems-validation.js';
import { commitSubRows, connectSubSection, disconnectSubSection, refreshField, renderSubSection, rowPanelKey } from './sub-section-shell.js';
import { deleteRow, numberField, onFieldEdit, parseNumber, rowContext, setRowMarker, textField, makePanel } from './row-builders.js';

const LEVEL = 'units';

const CAPTION = 'Create units to display the label instead of showing the unit id on the main screen. You can drag and drop them to rearrange. Pick the system the units belong to.';

const SPEC = { level: LEVEL, caption: CAPTION, addLabel: 'New unit', rowPrefix: 'unit', listen: [], buildRow: unitRow };

function freshRows(component) {
  return getAdminContext().store.getState()[`subsection:${LEVEL}:${component.systemId}`]?.working ?? [];
}

function unitRow(component, unit, index, rows) {
  // errorsFor recomputes unitErrors on the current list: a duplicate identifier check must
  // find the row the value collides with as the list now is
  const errorsFor = (list) => unitErrors(list[index], list);

  const errors = errorsFor(rows);

  const key = rowPanelKey(component, unit, index);
  const ctx = rowContext(component, key);

  const details = makePanel(component.openState, key, unit.label?.trim() || 'NewUnit', Object.keys(errors).length,
    { index, total: rows.length });

  const update = (patch, field, name) => {
    const next = freshRows(component).map((u, i) => (i === index ? { ...u, ...patch } : u));

    commitSubRows(component, next, true);

    const nextErrors = errorsFor(next);

    if (field) refreshField(component, field, nextErrors[name] ?? '');

    setRowMarker(details, Object.keys(nextErrors).length > 0);
  };

  const refField = numberField(ctx, details, 'unitRef', 'Id', 'Unit identifier in decimal format. You can define a unique unit identifier here.', unit.unitRef, errors.unitRef);
  refField.input.min = '1';
  refField.input.step = '1';
  onFieldEdit(refField.input, () => update({ unitRef: parseNumber(refField.input.value) }, refField.field, 'unitRef'));

  const fromField = numberField(ctx, details, 'unitFrom', 'Range from', 'Unit identifier range from.', unit.unitFrom, errors.unitFrom);
  fromField.input.min = '1';
  fromField.input.step = '1';
  fromField.input.placeholder = 'From';
  onFieldEdit(fromField.input, () => update({ unitFrom: parseNumber(fromField.input.value) }, fromField.field, 'unitFrom'));

  const toField = numberField(ctx, details, 'unitTo', 'Range to', 'Unit identifier range to.', unit.unitTo, errors.unitTo);
  toField.input.min = '1';
  toField.input.step = '1';
  toField.input.placeholder = 'To';
  onFieldEdit(toField.input, () => update({ unitTo: parseNumber(toField.input.value) }, toField.field, 'unitTo'));

  const labelField = textField(ctx, details, 'label', 'Label', 'Unit label.', unit.label, errors.label, true);
  onFieldEdit(labelField.input, () => update({ label: labelField.input.value }, labelField.field, 'label'));

  deleteRow(details, 'Delete unit', () => {
    commitSubRows(component, freshRows(component).filter((_, i) => i !== index));
  });

  return details;
}

class RdioAdminUnits extends HTMLElement {
  connectedCallback() {
    if (this.dataset.bound) return;
    this.dataset.bound = '1';

    connectSubSection(this, SPEC);
  }

  disconnectedCallback() {
    disconnectSubSection(this);
  }

  render() {
    renderSubSection(this);
  }
}

customElements.define('rdio-admin-units', RdioAdminUnits);
