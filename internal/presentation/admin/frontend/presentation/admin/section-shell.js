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

// Shared admin section scaffolding: a per-section save bar bound to the section:<name> slice,
// plus drag-sort helpers and the reorderAfterDrag 1-based order rewrite.

import { getAdminContext } from '../../application/admin-context.js';
import { announce, showSnackbar } from '../../../../common/frontend/presentation/ui/primitives.js';

const SECTION_LABELS = {
  access: 'Access',
  apikeys: 'API keys',
  dirwatch: 'Dirwatch',
  downstreams: 'Downstreams',
  groups: 'Groups',
  mcp: 'MCP Server',
  options: 'Options',
  systems: 'Systems',
  tags: 'Tags',
};

export function sectionLabel(name) {
  return SECTION_LABELS[name] ?? name;
}

export function sectionSlice(name) {
  return getAdminContext().store.getState()[`section:${name}`];
}

export function bindSectionSlice(name, callback) {
  return getAdminContext().store.subscribe([`section:${name}`], () => callback(sectionSlice(name)));
}

// Current editable copy of the section; sections always edit through this.
export function sectionWorking(name) {
  return sectionSlice(name)?.working;
}

// Config for the systems-selection dialog: the working copies of the
// groups, tags and systems sections.
export function selectionConfig() {
  return {
    groups: sectionWorking('groups') ?? [],
    tags: sectionWorking('tags') ?? [],
    systems: sectionWorking('systems') ?? [],
  };
}

export function setSectionWorking(name, value) {
  getAdminContext().useCases.setSectionWorking(name, value);
}

export function setSectionInvalid(name, invalid) {
  getAdminContext().useCases.setSectionInvalid(name, invalid);
}

// The subsection:<level>:<systemId> slice carries the same state a section slice does.
export function subSlice(level, systemId) {
  return getAdminContext().store.getState()[`subsection:${level}:${systemId}`];
}

export function bindSubSlice(level, systemId, callback) {
  return getAdminContext().store.subscribe([`subsection:${level}:${systemId}`], () => callback(subSlice(level, systemId)));
}

export function subWorking(level, systemId) {
  return subSlice(level, systemId)?.working;
}

export function setSubWorking(level, systemId, value) {
  getAdminContext().useCases.setSubSectionWorking(level, systemId, value);
}

export function setSubInvalid(level, systemId, invalid) {
  getAdminContext().useCases.setSubSectionInvalid(level, systemId, invalid);
}

// The system's blacklist, edited by the talkgroups section beside its rows and saved with them.
export function blacklistsSlice(systemId) {
  return getAdminContext().store.getState()[`blacklists:${systemId}`];
}

export function bindBlacklistsSlice(systemId, callback) {
  return getAdminContext().store.subscribe([`blacklists:${systemId}`], () => callback(blacklistsSlice(systemId)));
}

export function blacklistsWorking(systemId) {
  return blacklistsSlice(systemId)?.working ?? '';
}

export function setBlacklistsWorking(systemId, value) {
  getAdminContext().useCases.setBlacklistsWorking(systemId, value);
}

// markedRowCounts counts the rows the section's own panels carry the "Invalid row"
// marker on. The count is read off the page rather than out of the store because a mark
// moves while the operator types, with no store change behind it: reading the panels is
// the one place the number the bar says and the marks the operator sees cannot disagree.
// A section builds no card, or builds no marked rows, reports none and its bar says the
// plain sentence.
function markedRowCounts(bar) {
  let card = null;

  for (let node = bar?.parent; node; node = node.parent) {
    const classes = (node.className ?? '').split(/\s+/);

    if (classes.includes('rdio-admin-card')) {
      card = node;

      break;
    }
  }

  if (!card) return 0;

  let marked = 0;

  const visit = (node) => {
    if ((node.className ?? '').split(/\s+/).includes('row-invalid')) marked += 1;

    for (const child of node.children ?? []) visit(child);
  };

  for (const child of card.children ?? []) visit(child);

  return marked;
}

class RdioAdminSectionBar extends HTMLElement {
  connectedCallback() {
    if (this.dataset.bound) return;
    this.dataset.bound = '1';

    // A bar bound to one level of one system carries `data-subsection`
    // ("<level>:<systemId>") instead of `data-section`.
    if (this.dataset.subsection) {
      const [level, systemId] = this.dataset.subsection.split(':');

      this.level = level;
      this.systemId = Number(systemId);

      this.unsubscribe = bindSubSlice(level, this.systemId, () => this.render());

      // talkgroups saves with the system's blacklist: its bar binds the blacklists slice too.
      if (level === 'talkgroups') this.unsubscribeBlacklists = bindBlacklistsSlice(this.systemId, () => this.render());
    } else {
      this.unsubscribe = bindSectionSlice(this.dataset.section, () => this.render());
    }

    this.render();
  }

  disconnectedCallback() {
    this.unsubscribe?.();
    this.unsubscribeBlacklists?.();
  }

  render() {
    const name = this.dataset.section;

    const slice = this.level ? subSlice(this.level, this.systemId) : sectionSlice(name);

    if (!slice) return;

    const blacklists = this.level === 'talkgroups' ? blacklistsSlice(this.systemId) : null;

    const dirty = slice.dirty || blacklists?.dirty === true;
    const invalid = slice.invalid || blacklists?.invalid === true;
    const conflict = slice.conflict || blacklists?.conflict === true;

    // The bar names a level by the system's reference number, the number the operator
    // types into the fields; the scaffold hands it over, else the store row id is used.
    const label = this.level
      ? `the ${this.level} of system ${this.dataset.systemRef || this.systemId}`
      : sectionLabel(name);

    const bar = document.createElement('div');
    bar.className = 'rdio-admin-section-bar';

    if (conflict) {
      const banner = document.createElement('div');
      banner.className = 'rdio-admin-conflict';
      banner.setAttribute('role', 'alert');

      const message = document.createElement('span');
      message.textContent = 'The server changed this section while you were editing it.';

      const reload = document.createElement('button');
      reload.type = 'button';
      reload.className = 'rdio-button-mini';
      reload.textContent = 'Reload from server';
      reload.addEventListener('click', () =>
        this.level ? getAdminContext().useCases.reloadSubSection(this.level, this.systemId) : getAdminContext().useCases.reloadSection(name));

      banner.append(message, reload);
      bar.append(banner);
    }

    // A dark Save carries no reason on its own, and a rule about a value a row never
    // builds leaves that row with nothing but its marker. So the bar names the hold
    // beside its controls: how many rows the section's own panels carry that marker, or a
    // plain sentence where a section builds no rows to mark. It is a polite status, not an
    // alert — a standing state the operator is working through, read when it appears
    // rather than repeated on every repaint — and the dark Save names it so the control
    // explains itself.
    const marked = markedRowCounts(this);
    const holdId = `hold-${this.level ? `${this.level}-${this.systemId}` : name}`;

    if (invalid) {
      const line = document.createElement('div');
      line.className = 'rdio-admin-hold';
      line.id = holdId;
      line.setAttribute('role', 'status');
      line.textContent = marked > 0
        ? `${marked} ${marked === 1 ? 'row is' : 'rows are'} marked Invalid row and must be corrected before this section can be saved.`
        : 'This section has an error that must be corrected before it can be saved.';

      bar.append(line);
    }

    const save = document.createElement('button');
    save.type = 'button';
    save.className = 'rdio-button save';
    save.textContent = 'Save';
    save.disabled = !dirty || invalid;

    // Only a dark Save explains itself: an enabled one carries no hold to name.
    if (save.disabled && invalid) save.setAttribute('aria-describedby', holdId);
    save.addEventListener('click', async () => {
      const ok = this.level
        ? await getAdminContext().useCases.saveSubSection(this.level, this.systemId)
        : await getAdminContext().useCases.saveSection(name);

      // The save bar also speaks the result through the polite announce region: the operator
      // may not be looking at the rows when it lands.
      if (!ok) {
        showSnackbar(`Unable to save ${label}`);
        announce(`Save failed: ${label}`);
      } else {
        announce('Saved');
      }
    });

    const discard = document.createElement('button');
    discard.type = 'button';
    discard.className = 'rdio-button-mini discard';
    discard.textContent = 'Discard';
    discard.disabled = !dirty && !conflict;
    discard.addEventListener('click', () =>
      this.level ? getAdminContext().useCases.discardSubSection(this.level, this.systemId) : getAdminContext().useCases.discardSection(name));

    bar.append(save, discard);

    this.replaceChildren(bar);
  }
}

customElements.define('rdio-admin-section-bar', RdioAdminSectionBar);

// display order: order ascending, missing order sorts last
export function sortedByOrder(list) {
  return [...(list ?? [])].sort((a, b) => (a.order || 0) - (b.order || 0));
}

// announceMove names the row moved and its place in the list, so keyboard and drag
// reorder sound the same to the listener.
function announceMove(label, index, total) {
  announce(`${label}, position ${index + 1} of ${total}`);
}

// Native HTML5 drag sorting for a container whose direct children carry
// [data-drag] + draggable. onReorder(from, to) receives display indices.
export function attachDragSort(container, onReorder) {
  let fromIndex = null;

  const rows = () => [...container.querySelectorAll(':scope > [data-drag]')];

  // The shared reorder both routes go through: Move buttons and drag both call onReorder
  // and announce the move.
  const move = (from, to) => {
    const label = rows()[from]?.querySelector('.row-title')?.textContent.trim() ?? '';

    onReorder(from, to);

    announceMove(label, to, rows().length);
  };

  container.addEventListener('dragstart', (ev) => {
    const row = ev.target.closest('[data-drag]');

    if (!row) return;

    fromIndex = rows().indexOf(row);

    ev.dataTransfer.effectAllowed = 'move';

    row.classList.add('dragging');
  });

  container.addEventListener('dragover', (ev) => {
    if (fromIndex === null) return;

    ev.preventDefault();

    ev.dataTransfer.dropEffect = 'move';
  });

  container.addEventListener('drop', (ev) => {
    if (fromIndex === null) return;

    ev.preventDefault();

    const from = fromIndex;
    const row = ev.target.closest('[data-drag]');
    const to = row ? rows().indexOf(row) : -1;

    fromIndex = null;

    row?.classList.remove('dragging');

    if (to !== -1 && to !== from) move(from, to);
  });

  container.addEventListener('dragend', () => {
    fromIndex = null;

    for (const row of rows()) row.classList.remove('dragging');
  });

  // Move up/down buttons reach the same onReorder as the drop. preventDefault matters:
  // the buttons sit inside the row's summary control, and moving a row must not open it.
  container.addEventListener('click', (ev) => {
    const button = ev.target?.closest?.('[data-move]');

    if (!button || button.disabled) return;

    ev.preventDefault();

    const from = rows().indexOf(button.closest('[data-drag]'));
    const to = button.dataset.move === 'up' ? from - 1 : from + 1;

    if (from === -1 || to < 0 || to >= rows().length) return;

    move(from, to);
  });
}

// Legacy drop(): move the dropped row inside the sorted list, then rewrite
// every row's order to its 1-based index.
export function reorderAfterDrag(list, fromIndex, toIndex) {
  const sorted = sortedByOrder(list);

  const [item] = sorted.splice(fromIndex, 1);

  sorted.splice(toIndex, 0, item);

  return sorted.map((moved, index) => ({ ...moved, order: index + 1 }));
}
