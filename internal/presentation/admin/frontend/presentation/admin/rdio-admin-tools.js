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

// rdio-admin-tools: admin tools, not a config section: no section bar.
// The CSV imports apply themselves: the click stores the imported rows, the
// groups and tags they introduce, and the merged list through the endpoints
// that already exist, and the snackbar names the outcome. The talkgroups file
// reads in either the Radio Reference or the Trunk Recorder layout, chosen
// with the style selector; the units file has a single layout. The config
// import still stages each section for its own save.

import { getAdminContext } from '../../application/admin-context.js';
import { ADMIN_CONFIG_SECTIONS } from '../../../../common/frontend/domain/config.js';
import { migrateLegacyConfig } from '../../domain/config-legacy-keys.js';
import { parseCsv, TALKGROUP_CSV_STYLES } from '../../domain/csv-import.js';
import { version } from '../../../../common/frontend/infrastructure/version.js';
import { sectionWorking, setSectionWorking } from './section-shell.js';
import { passwordPanel } from './password-panel.js';
import { showSnackbar } from '../../../../common/frontend/presentation/ui/primitives.js';

// The caption states the style in force and lists the columns the file holds
// under the names the source projects use; chapter 15 of the guide states the
// same two lists.
const TALKGROUP_CSV_SOURCE_COLUMNS = {
  'radio-reference': 'Decimal, Hex, Alpha Tag, Mode, Description, Tag, Category',
  'trunk-recorder': 'Decimal, Hex, Mode, Alpha Tag, Description, Tag, Category, Priority',
};

// the style the id names: an id the table does not hold falls back to the
// default, the table's first entry.
function talkgroupStyle(styleId) {
  return TALKGROUP_CSV_STYLES.find((style) => style.id === styleId) ?? TALKGROUP_CSV_STYLES[0];
}

function talkgroupCaption(styleId) {
  const style = talkgroupStyle(styleId);

  return `Upload a talkgroups CSV file in the ${style.label} style (${TALKGROUP_CSV_SOURCE_COLUMNS[style.id]} columns). Missing groups and tags are created automatically.`;
}

class RdioAdminTools extends HTMLElement {
  connectedCallback() {
    if (this.dataset.bound) return;
    this.dataset.bound = '1';

    this.render();
  }

  render() {
    const root = document.createElement('div');
    root.className = 'rdio-admin-card tools';

    root.append(this.exportPanel());
    root.append(this.importPanel());
    root.append(this.csvPanel('talkgroups', 'Import talkgroups', talkgroupCaption));
    root.append(this.csvPanel('units', 'Import units', () => 'Upload a units CSV file (id, label columns).'));
    root.append(passwordPanel());

    this.replaceChildren(root);
  }

  panel(title, iconName) {
    const details = document.createElement('details');
    details.className = 'rdio-admin-row';

    const summary = document.createElement('summary');

    const icon = document.createElement('i');
    icon.className = 'material-icons';
    icon.setAttribute('aria-hidden', 'true');
    icon.textContent = iconName;

    const titleSpan = document.createElement('span');
    titleSpan.className = 'row-title';
    titleSpan.textContent = title;

    summary.append(icon, titleSpan);
    details.append(summary);

    return details;
  }

  // filePicker: mini button opening a hidden native input, with a
  // caption for the chosen file name: the native picker button is
  // browser-styled, so it never sits in a row itself.
  filePicker(accept, onChange) {
    const input = document.createElement('input');
    input.type = 'file';
    input.accept = accept;
    input.hidden = true;

    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'rdio-button-mini';
    button.innerHTML = `<i class="material-icons" aria-hidden="true">upload_file</i><span>Choose file</span>`;
    button.addEventListener('click', () => input.click());

    const name = document.createElement('span');
    name.className = 'file-name';

    input.addEventListener('change', () => {
      const file = input.files?.item(0);

      name.textContent = file ? file.name : '';

      // Reset so picking the same file again fires the change event.
      input.value = '';

      if (file) onChange(file);
    });

    return { button, name, input };
  }

  // export config and import config stay two panels: a button and a
  // file picker in one panel read as a single flow that does not exist.

  exportPanel() {
    const details = this.panel('Export config', 'file_download');

    const exportButton = document.createElement('button');
    exportButton.type = 'button';
    exportButton.className = 'rdio-button-mini';
    exportButton.textContent = 'Export config';
    exportButton.addEventListener('click', async () => {
      const { api } = getAdminContext();

      try {
        const res = await api.getConfig();

        this.downloadFile(`rdio-scanner-${version}.config.json`, JSON.stringify(res.config));

        showSnackbar('Config exported');
      } catch {
        showSnackbar('Unable to export config');
      }
    });

    const captionEl = document.createElement('p');
    captionEl.className = 'caption';
    captionEl.textContent = 'Export downloads the saved config as JSON.';

    const row = document.createElement('div');
    row.className = 'row top';
    row.append(exportButton);

    details.append(captionEl, row);

    return details;
  }

  importPanel() {
    const details = this.panel('Import config', 'file_upload');

    const picker = this.filePicker('.json,application/json', async (file) => {
      try {
        const config = migrateLegacyConfig(JSON.parse(await file.text()));

        let imported = 0;

        for (const name of ADMIN_CONFIG_SECTIONS) {
          if (config[name] === undefined) continue;

          setSectionWorking(name, config[name]);

          imported += 1;
        }

        showSnackbar(`Config imported into ${imported} sections — save each section to apply`);
      } catch {
        showSnackbar('Invalid config file');
      }
    });

    const captionEl = document.createElement('p');
    captionEl.className = 'caption';
    captionEl.textContent = 'Choose a config JSON file to load it into the section working copies, then save each section to apply.';

    const row = document.createElement('div');
    row.className = 'row top';
    row.append(picker.button, picker.name);

    details.append(captionEl, row, picker.input);

    return details;
  }

  // --- csv imports ---------------------------------------------------------------

  csvPanel(kind, title, caption) {
    const details = this.panel(title, kind === 'talkgroups' ? 'group_work' : 'directions_car');

    // The talkgroups file reads in one of the style table's layouts: the
    // selector picks the style in force, the caption and the preview follow
    // it, and the import click names it. The units file has one layout and
    // the units panel offers no style.
    const talkgroups = kind === 'talkgroups';

    let styleId = TALKGROUP_CSV_STYLES[0].id;

    const captionEl = document.createElement('p');
    captionEl.className = 'caption';
    captionEl.textContent = caption(styleId);

    let styleSelect = null;

    if (talkgroups) {
      styleSelect = document.createElement('rdio-select');

      styleSelect.setAttribute('options', JSON.stringify(TALKGROUP_CSV_STYLES.map((style) => [style.id, style.label])));
      styleSelect.setAttribute('value', styleId);
      styleSelect.setAttribute('aria-label', 'CSV style');

      styleSelect.addEventListener('change', (ev) => {
        if (typeof ev.detail !== 'string') return;

        styleId = ev.detail;

        captionEl.textContent = caption(styleId);
        renderTable();
      });
    }

    // Target system: saved systems only (imported rows need a real id).
    const systemSelect = document.createElement('rdio-select');

    const systems = (sectionWorking('systems') ?? []).filter((system) => typeof system.id === 'number' && system.id > 0);

    systemSelect.setAttribute('options', JSON.stringify(systems.map((system) => [String(system.id), system.label])));
    systemSelect.setAttribute('aria-label', 'System');

    let systemId = systems[0] ? String(systems[0].id) : '';

    if (systemId) systemSelect.setAttribute('value', systemId);

    systemSelect.addEventListener('change', (ev) => {
      if (typeof ev.detail === 'string') systemId = ev.detail;
    });

    let rows = [];

    const table = document.createElement('table');
    table.className = 'rdio-admin-csv-preview';

    const importButton = document.createElement('button');
    importButton.type = 'button';
    importButton.className = 'rdio-button-mini import';
    importButton.textContent = kind === 'talkgroups' ? 'Import talkgroups' : 'Import units';
    importButton.disabled = true;

    const renderTable = () => {
      const head = document.createElement('tr');

      for (const column of kind === 'talkgroups' ? ['id', 'label', 'name', 'tag', 'group'] : ['id', 'label']) {
        const th = document.createElement('th');
        th.textContent = column;
        head.append(th);
      }

      table.replaceChildren(head);

      // the rows stay raw: the style in force picks the columns the preview
      // reads, so a style change re-reads the kept rows.
      const columns = talkgroups ? talkgroupStyle(styleId).columns : [0, 1];

      for (const [rowIndex, row] of rows.entries()) {
        const tr = document.createElement('tr');

        const cells = columns.map((column) => row[column]);

        for (const cell of cells) {
          const td = document.createElement('td');
          td.textContent = cell ?? '';
          tr.append(td);
        }

        const action = document.createElement('td');

        const remove = document.createElement('button');
        remove.type = 'button';
        remove.className = 'rdio-icon-button';
        remove.setAttribute('aria-label', 'Remove row');
        remove.innerHTML = '<i class="material-icons" aria-hidden="true">delete</i>';
        remove.addEventListener('click', () => {
          rows = rows.filter((_, i) => i !== rowIndex);

          renderTable();
          importButton.disabled = rows.length === 0;
        });

        action.append(remove);
        tr.append(action);
        table.append(tr);
      }

      importButton.disabled = rows.length === 0;
    };

    const picker = this.filePicker('.csv,text/csv', async (file) => {
      rows = parseCsv(await file.text());

      renderTable();
    });

    importButton.addEventListener('click', async () => {
      const system = systems.find((s) => String(s.id) === systemId);

      if (!system || rows.length === 0) return;

      // the click fires requests: the button stays dark while the apply runs.
      importButton.disabled = true;

      const { useCases } = getAdminContext();

      const result = await useCases.importCsv(kind, system.id, rows, styleId);

      if (result.applied) {
        rows = [];

        renderTable();

        showSnackbar(kind === 'talkgroups' ? 'Talkgroups imported and stored' : 'Units imported and stored');

        return;
      }

      // the rows stay for the retry: the stages match groups and tags by label,
      // so a second click duplicates nothing.
      importButton.disabled = rows.length === 0;

      if (result.pending) {
        showSnackbar(`Import refused — unsaved edits in ${result.pending.join(', ')}`);
      } else {
        const stored = result.stored.length > 0
          ? ` — ${result.stored.join(' and ')} ${result.stored.length === 1 ? 'was' : 'were'} already stored`
          : '';

        showSnackbar(`Import failed at the ${result.stage} stage${stored}`);
      }
    });

    const top = document.createElement('div');
    top.className = 'row top';

    if (talkgroups) top.append(styleSelect);

    top.append(systemSelect, picker.button, picker.name);

    const bottom = document.createElement('div');
    bottom.className = 'row bottom';
    bottom.append(importButton);

    details.append(captionEl, top, picker.input, table, bottom);

    return details;
  }

  downloadFile(fileName, contents) {
    const blob = new Blob([contents], { type: 'application/json' });

    const url = URL.createObjectURL(blob);

    const anchor = document.createElement('a');
    anchor.href = url;
    anchor.download = fileName;

    document.body.append(anchor);
    anchor.click();
    anchor.remove();

    URL.revokeObjectURL(url);
  }
}

customElements.define('rdio-admin-tools', RdioAdminTools);
