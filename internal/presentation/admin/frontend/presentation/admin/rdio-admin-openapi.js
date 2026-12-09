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

// rdio-admin-openapi: endpoint groups derived from the docs/openapi.json contract, shown by
// rdio-admin-openapi-box; a fetch failure renders one honest caption. Informational only:
// no save bar, no store slice, no requests beyond the fetch.

import './openapi-box.js';

import { buildOpenApiGroups } from '../../domain/openapi-view.js';

class RdioAdminOpenApi extends HTMLElement {
  async connectedCallback() {
    if (this.dataset.bound) return;
    this.dataset.bound = '1';

    const root = document.createElement('div');
    root.className = 'rdio-admin-card openapi';

    const intro = document.createElement('p');
    intro.className = 'caption';
    intro.textContent = 'Every entry point the server answers, read from the OpenAPI contract. The administration interface uses these; the same calls work from any HTTP client. Admin endpoints take the raw JWT in the Authorization header, no Bearer prefix; the capture endpoints authenticate with the key form field.';

    root.append(intro);

    this.replaceChildren(root);

    let contract;

    try {
      const res = await fetch('openapi.json');

      if (!res.ok) throw new Error(`openapi.json answered ${res.status}`);

      contract = await res.json();
    } catch {
      const note = document.createElement('p');
      note.className = 'caption';
      note.textContent = 'The API contract is not available.';

      root.append(note);

      return;
    }

    for (const group of buildOpenApiGroups(contract)) {
      const box = document.createElement('rdio-admin-openapi-box');

      box.group = group;

      // In the browser the append connects the box; the bound guard makes the
      // explicit call here safe for both worlds.
      box.connectedCallback();

      root.append(box);
    }
  }
}

customElements.define('rdio-admin-openapi', RdioAdminOpenApi);
