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

// rdio-admin-groups: collapsible panels, one row open at a time, drag-sortable
// New Group inserts first, opens alone; hidden id/order round-trip; shared Save bar

import { getAdminContext } from '../../application/admin-context.js';
import { playAlert } from './play-alert.js';
import {
  attachDragSort,
  reorderAfterDrag,
  sectionSlice,
  sectionWorking,
  setSectionInvalid,
  setSectionWorking,
  sortedByOrder,
} from './section-shell.js';
import {
  attachSingleOpenRule,
  makePanel,
  markField,
  markRequired,
  markRowIdentity,
  onFieldEdit,
  rowKey,
  setRowMarker,
  setRowMoveLabels,
} from './row-builders.js';
import { clearReached, harvestReached, restoreReached } from './sub-section-shell.js';

const NAME = 'groups';

// the grp panel prefix keys open state: the open row follows what the section remembers
const PANEL_PREFIX = 'grp';

const LEDS = ['blue', 'cyan', 'green', 'magenta', 'orange', 'red', 'white', 'yellow'];

export function titleCase(value) {
  return String(value)
    .toLowerCase()
    .replace(/(^|\s)([a-z])/g, (_, space, char) => space + char.toUpperCase());
}

export function groupRowErrors(row) {
  const errors = {};

  if (!row.label) errors.label = 'Label is required';

  return errors;
}

class RdioAdminGroups extends HTMLElement {
  connectedCallback() {
    if (this.dataset.bound) return;
    this.dataset.bound = '1';

    const { store } = getAdminContext();

    // reached fields of the groups working copy, keyed by the section:groups slice
    this.reached = new Set();
    this.rowKeyPrefix = `section:${NAME}`;

    // openState holds the operator's open rows across the store's rebuilds
    this.openState = new Map();

    this.unsubscribe = store.subscribe([`section:${NAME}`, 'alerts'], () => this.render());

    this.render();
  }

  disconnectedCallback() {
    this.unsubscribe?.();
  }

  get rows() {
    return sortedByOrder(sectionWorking(NAME));
  }

  get alerts() {
    return getAdminContext().store.getState().alerts ?? {};
  }

  render() {
    const slice = sectionSlice(NAME);

    if (!slice || slice.working === this.internalEdit) return;

    // open rows are read off the page into the map just before the rows are rebuilt
    for (const details of this.querySelectorAll('details[data-key]')) {
      this.openState.set(details.dataset.key, details.open);
    }

    harvestReached(this);

    // a working copy matching the server baseline leaves every field unreached
    if (!slice.dirty) clearReached(this, this.rowKeyPrefix);

    const rows = this.rows;
    const alerts = this.alerts;
    const errorFields = [];

    const root = document.createElement('div');
    root.className = 'rdio-admin-card groups';

    const top = document.createElement('div');
    top.className = 'row top';

    const intro = document.createElement('p');
    intro.textContent = 'All system talkgroups must be associated with a group, which is then used to toggle between active talkgroups.';

    const add = document.createElement('button');
    add.type = 'button';
    add.className = 'rdio-button-mini add';
    add.textContent = 'New Group';
    add.addEventListener('click', () => this.add());

    top.append(intro, add);
    root.append(top);

    if (!rows.length) {
      const empty = document.createElement('p');
      empty.className = 'rdio-admin-empty';
      empty.textContent = 'No defined Groups';
      root.append(empty);
    }

    const list = document.createElement('div');
    list.className = 'rdio-admin-rows';

    rows.forEach((row, index) => list.append(this.rowElement(row, index, alerts, errorFields)));

    attachDragSort(list, (from, to) => this.commitRows(reorderAfterDrag(this.rows, from, to)));

    // one open row keeps the list short: the save bar below needs no scrolling
    attachSingleOpenRule(list, this.openState);

    root.append(list);

    const bar = document.createElement('rdio-admin-section-bar');
    bar.dataset.section = NAME;
    root.append(bar);

    this.replaceChildren(root);

    for (const { field, message } of errorFields) field.setError(message);

    restoreReached(this);
  }

  rowElement(row, index, alerts, errorFields) {
    const errors = groupRowErrors(row);

    // grp:key panel key: the open row follows the operator's row, not the render place
    const key = `${PANEL_PREFIX}:${rowKey(row, index)}`;

    const panel = makePanel(this.openState, key, row.label || 'NewGroup', Object.keys(errors).length, { index, total: this.rows.length });

    const title = panel.querySelector('.row-title');

    // label
    const labelRow = this.descriptionRow('Label', 'Group label displayed on the main screen, on the search panel and on the select panel.');

    const labelField = document.createElement('rdio-form-field');
    const labelInput = document.createElement('input');
    labelInput.type = 'text';
    labelInput.value = row.label ?? '';
    labelInput.required = true;
    labelInput.setAttribute('aria-label', 'Label');
    onFieldEdit(labelInput, () => {
      this.updateRow(index, { label: labelInput.value });
      labelField.setError(labelInput.value ? '' : 'Label is required');
      title.textContent = labelInput.value || 'NewGroup';
      setRowMoveLabels(panel, title.textContent);
      setRowMarker(panel, !labelInput.value);
    });
    labelField.append(labelInput);
    labelRow.append(labelField);
    panel.append(labelRow);

    markField(this, labelField, rowKey(row, index), 'label');
    markRequired(labelField, labelRow.querySelector('.field-title'));

    if (errors.label) errorFields.push({ field: labelField, message: errors.label });

    // audio alert select, audition through playAlert
    const alertRow = this.descriptionRow('Audio alert', 'Prefixes an alert sound to all calls assigned to this group. The alert assignment order is as follows: Group -> Tag -> System -> Talkgroup.');

    const alertField = document.createElement('rdio-form-field');
    const alertSelect = document.createElement('rdio-select');
    alertSelect.setAttribute('options', JSON.stringify([['', 'No Alert'], ...Object.keys(alerts).map((name) => [name, titleCase(name)])]));
    alertSelect.setAttribute('value', row.alert ?? '');
    alertSelect.setAttribute('aria-label', 'Audio alert');
    alertSelect.addEventListener('change', (ev) => {
      // ignore the bubbled native change (null/undefined detail); only the
      // primitive's CustomEvent carries the string value.
      if (typeof ev.detail !== 'string') return;

      this.updateRow(index, { alert: ev.detail });
      playAlert(this.alerts, ev.detail);
    });
    alertField.append(alertSelect);
    alertRow.append(alertField);
    panel.append(alertRow);

    // led
    const ledRow = this.descriptionRow('Led Color', 'The default LED color is green but it can be changed at several levels. The color assignment order is as follows: Group -> Tag -> System -> Talkgroup.');

    const ledField = document.createElement('rdio-form-field');
    const ledSelect = document.createElement('rdio-select');
    ledSelect.setAttribute('options', JSON.stringify([['', 'Default'], ...LEDS.map((led) => [led, titleCase(led)])]));
    ledSelect.setAttribute('value', row.led ?? '');
    ledSelect.setAttribute('aria-label', 'Led Color');
    ledSelect.addEventListener('change', (ev) => {
      if (typeof ev.detail === 'string') this.updateRow(index, { led: ev.detail });
    });
    ledField.append(ledSelect);
    ledRow.append(ledField);
    panel.append(ledRow);

    const bottom = document.createElement('div');
    bottom.className = 'row bottom';

    const remove = document.createElement('button');
    remove.type = 'button';
    remove.className = 'rdio-button-mini delete warn';
    remove.textContent = 'Delete Group';
    remove.addEventListener('click', () => {
      this.commitRows(this.rows.filter((_, i) => i !== index));
    });

    bottom.append(remove);
    panel.append(bottom);

    return panel;
  }

  descriptionRow(title, text) {
    const row = document.createElement('div');
    row.className = 'row';

    const description = document.createElement('p');
    description.innerHTML = '<span class="field-title"></span><br><span class="field-caption"></span>';
    description.querySelector('.field-title').textContent = title;
    description.querySelector('.field-caption').textContent = text;

    row.append(description);

    return row;
  }

  updateRow(index, patch) {
    this.commitRows(this.rows.map((row, i) => (i === index ? { ...row, ...patch } : row)), true);
  }

  // every rows commit carries section validity for the Save control a drop re-reads the
  // rows the store holds, not typed values left in rows not rebuilt.
  commitRows(rows, selfEdit = false) {
    if (selfEdit) this.internalEdit = rows;

    setSectionWorking(NAME, rows);
    setSectionInvalid(NAME, rows.some((row) => Object.keys(groupRowErrors(row)).length > 0));
  }

  add() {
    const fresh = markRowIdentity({ alert: '', label: '', led: '', order: 0 });

    // the added row opens as the section's one open row open details close on the page
    // too: the next render reads open rows from the DOM.
    for (const row of this.querySelectorAll('details[data-key]')) row.open = false;

    this.openState.clear();
    this.openState.set(`${PANEL_PREFIX}:${rowKey(fresh, 0)}`, true);

    this.commitRows([fresh, ...this.rows]);
  }
}

customElements.define('rdio-admin-groups', RdioAdminGroups);
