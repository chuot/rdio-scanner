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

// rdio-admin-systems: the system level only: sites, talkgroups and
// units are saved on their own in the per-level sections.

import { playAlert } from './play-alert.js';
import { systemErrors, systemsSectionInvalid } from '../../domain/systems-validation.js';
import { getAdminContext } from '../../application/admin-context.js';
import {
  attachDragSort,
  bindSectionSlice,
  reorderAfterDrag,
  sectionSlice,
  sectionWorking,
  setSectionInvalid,
  setSectionWorking,
  sortedByOrder,
} from './section-shell.js';
import {
  attachSingleOpenRule,
  deleteRow,
  markRowIdentity,
  numberField,
  onFieldEdit,
  parseNumber,
  rowContext,
  rowKey,
  selectField,
  setRowMarker,
  textareaField,
  textField,
  titleCase,
  toggleField,
  makePanel,
} from './row-builders.js';
import { clearReached, harvestReached, refreshField, restoreReached } from './sub-section-shell.js';

const NAME = 'systems';

const LEDS = [
  ['', 'Default'],
  ['blue', 'Blue'],
  ['cyan', 'Cyan'],
  ['green', 'Green'],
  ['magenta', 'Magenta'],
  ['orange', 'Orange'],
  ['red', 'Red'],
  ['white', 'White'],
  ['yellow', 'Yellow'],
];

const TYPES = [
  ['', 'No Type'],
  ['am', 'AM'],
  ['dmr', 'DMR'],
  ['edacs', 'EDACS'],
  ['fm', 'FM'],
  ['nfm', 'NFM'],
  ['nxdn', 'NXDN'],
  ['p25', 'P25'],
  ['provoice', 'Provoice'],
  ['smartnet', 'SmartNet'],
  ['tetra', 'Tetra'],
];

const TYPE_CAPTION = [
  ['AM', 'Amplitude modulation.'],
  ['DMR', 'Digital mobile radio system.'],
  ['EDACS', 'Enhanced digital access communications system.'],
  ['FM', 'Frequency modulation.'],
  ['NFM', 'Narrow frequency modulation.'],
  ['NXDN', 'Next Generation Digital Narrowband radio system.'],
  ['P25', 'APCO-25 radio system.'],
  ['Provoice', 'EDACS Provoice radio system.'],
  ['SmartNet', 'Motorola SmartNet radio system.'],
  ['Tetra', 'Trans european trunked radio system.'],
];

const ALERT_CAPTION = 'Prefixes an alert sound to all calls assigned from this system. The alert assignment order is as follows: Group -> Tag -> System -> Talkgroup.';
const LED_CAPTION = 'The default LED color is green but it can be changed at several levels. The color assignment order is as follows: Group -> Tag -> System -> Talkgroup.';

class RdioAdminSystems extends HTMLElement {
  connectedCallback() {
    if (this.dataset.bound) return;
    this.dataset.bound = '1';

    this.openState = new Map();
    this.reached = new Set();

    // The systems section renders one slice, so every field key it builds carries that slice's key.
    this.rowKeyPrefix = `section:${NAME}`;

    this.unsubscribe = bindSectionSlices(() => this.render());

    this.render();
  }

  disconnectedCallback() {
    this.unsubscribe?.();
  }

  get systems() {
    return sortedByOrder(sectionWorking(NAME));
  }

  render() {
    const slice = sectionSlice(NAME);

    if (!slice || slice.working === null || slice.working === this.internalEdit) return;

    for (const details of this.querySelectorAll('details[data-key]')) {
      this.openState.set(details.dataset.key, details.open);
    }

    harvestReached(this);

    // A section whose working copy matches the server's baseline — saved, discarded, or pushed
    // from the server — starts with every field unreached: the operator has touched nothing.
    if (!slice.dirty) clearReached(this, this.rowKeyPrefix);

    const systems = this.systems;

    const alerts = getAdminContext().store.getState().alerts ?? {};

    this.errorTargets = [];

    const root = document.createElement('div');
    root.className = 'rdio-admin-card systems';

    const top = document.createElement('div');
    top.className = 'row top';

    const intro = document.createElement('p');
    intro.textContent = 'This is where you define all your systems. Audio files to unknown systems/talkgroups won\'t be ingested unless the auto populate option is activated. You can also drag and drop systems to rearrange their order. The sites, talkgroups and units of a system are saved in their own sections.';

    const add = document.createElement('button');
    add.type = 'button';
    add.className = 'rdio-button-mini add';
    add.textContent = 'New system';
    add.addEventListener('click', () => this.addSystem());

    top.append(intro, add);
    root.append(top);

    const list = document.createElement('div');
    list.className = 'rdio-admin-rows';

    systems.forEach((system, index) => list.append(this.systemElement(system, index, systems, alerts)));

    attachDragSort(list, (from, to) => this.commit(reorderAfterDrag(this.systems, from, to), false));

    // attachSingleOpenRule: one row open at a time, so the save bar below
    // the list stays reachable without scrolling past opened rows.
    attachSingleOpenRule(list, this.openState);

    root.append(list);

    const bar = document.createElement('rdio-admin-section-bar');
    bar.dataset.section = NAME;
    root.append(bar);

    this.replaceChildren(root);

    for (const { field, error } of this.errorTargets) field.setError(error);

    restoreReached(this);

    setSectionInvalid(NAME, systemsSectionInvalid(systems, sectionWorking('groups') ?? [], sectionWorking('tags') ?? []));
  }

  // Model commit: field edits keep the rendered DOM (internalEdit guard);
  // structural changes (add/delete/drag) re-render. Invalid flag is always
  // recomputed from the committed value.
  commit(rows, selfEdit) {
    if (selfEdit) this.internalEdit = rows;

    setSectionWorking(NAME, rows);
    setSectionInvalid(NAME, systemsSectionInvalid(rows, sectionWorking('groups') ?? [], sectionWorking('tags') ?? []));
  }

  systemElement(system, index, systems, alerts) {
    // errorsFor recomputes systemErrors per read: duplicate identifier is
    // a whole-list rule, so the colliding row must be in the current list.
    const errorsFor = (list) => systemErrors(list[index], list);

    const errors = errorsFor(systems);

    const key = `sys:${rowKey(system, index)}`;
    const ctx = rowContext(this, key);

    const details = makePanel(this.openState, key, system.label?.trim() || 'NewSystem', Object.keys(errors).length,
      { index, total: systems.length });

    const update = (patch, field, name) => {
      const next = this.systems.map((s, i) => (i === index ? { ...s, ...patch } : s));

      this.commit(next, true);

      const nextErrors = errorsFor(next);

      if (field) refreshField(this, field, nextErrors[name] ?? '');

      setRowMarker(details, Object.keys(nextErrors).length > 0);
    };

    const refField = numberField(ctx, details, 'systemRef', 'Id', 'System identifier in decimal format.', system.systemRef, errors.systemRef, true);
    refField.input.min = '1';
    refField.input.step = '1';
    onFieldEdit(refField.input, () => update({ systemRef: parseNumber(refField.input.value) }, refField.field, 'systemRef'));

    const labelField = textField(ctx, details, 'label', 'Label', 'System label displayed on the main screen and on the search panel.', system.label, errors.label, true);
    onFieldEdit(labelField.input, () => update({ label: labelField.input.value }, labelField.field, 'label'));

    const alertOptions = [['', 'No Alert'], ...Object.keys(alerts).map((alert) => [alert, titleCase(alert)])];

    selectField(ctx, details, 'alert', 'Audio alert', ALERT_CAPTION, alertOptions, system.alert ?? '', (value) => {
      update({ alert: value });

      if (value) playAlert(alerts, value);
    });

    toggleField(details, 'Auto Populate', 'Allows the automatic creation of unconfigured talkgroups.', !!system.autoPopulate, (checked) => update({ autoPopulate: checked }));

    const delayField = numberField(ctx, details, 'delay', 'Delay', 'Delay in minutes before propagating calls to clients.', system.delay);
    delayField.input.min = '0';
    delayField.input.step = '1';
    delayField.input.placeholder = 'Minutes';
    delayField.input.addEventListener('change', () => update({ delay: parseNumber(delayField.input.value) }, delayField.field, 'delay'));

    selectField(ctx, details, 'led', 'Led Color', LED_CAPTION, LEDS, system.led ?? '', (value) => update({ led: value }));

    const blacklistsField = textareaField(ctx, details, 'blacklists', 'Blacklists', 'A comma separated list of talkgroup references. The server refuses every call on a talkgroup whose reference is in the list. The Blacklist action of the Talkgroups section adds a talkgroup to this list, and the click stores it with that talkgroup\'s rows.', system.blacklists ?? '', errors.blacklists);
    onFieldEdit(blacklistsField.textarea, () => update({ blacklists: blacklistsField.textarea.value }, blacklistsField.field, 'blacklists'));

    selectField(ctx, details, 'type', 'Type', null, TYPES, system.type ?? '', (value) => update({ type: value }), TYPE_CAPTION);

    const bottom = document.createElement('div');
    bottom.className = 'row bottom';

    const remove = document.createElement('button');
    remove.type = 'button';
    remove.className = 'rdio-button-mini delete warn';
    remove.textContent = 'Delete system';
    remove.addEventListener('click', () => {
      this.commit(this.systems.filter((_, i) => i !== index), false);
    });

    bottom.append(remove);
    details.append(bottom);

    return details;
  }

  addSystem() {
    const rows = [newSystemRow(), ...this.systems.map((row, i) => ({ ...row, order: i + 2 }))];

    // open the row the add control creates: the render that follows reads
    // the open rows off the page, so these stay closed until opened.
    for (const row of this.querySelectorAll('details[data-key]')) row.open = false;

    this.openState.clear();
    this.openState.set(`sys:${rowKey(rows[0], 0)}`, true);

    this.commit(rows, false);
  }
}

customElements.define('rdio-admin-systems', RdioAdminSystems);

function bindSectionSlices(callback) {
  const { store } = getAdminContext();

  return store.subscribe([`section:${NAME}`, 'section:groups', 'section:tags', 'alerts'], callback);
}

function newSystemRow() {
  return markRowIdentity({
    id: 0,
    order: 0,
    alert: '',
    autoPopulate: false,
    blacklists: '',
    delay: null,
    label: '',
    led: '',
    systemRef: null,
    sites: [],
    talkgroups: [],
    type: '',
    units: [],
  });
}
