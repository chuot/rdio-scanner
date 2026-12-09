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

// admin REST adapter. Auth: raw JWT in Authorization, no Bearer. 401 clears it.
// token and ends the session.

import { ADMIN_CONFIG_SECTIONS, SYSTEM_SUB_LEVELS } from '../../../common/frontend/domain/config.js';

export function createAdminApi({ fetchImpl = globalThis.fetch, storage, onUnauthorized = () => {} }) {
  async function request(method, path, body) {
    const res = await fetchImpl(`/api/admin${path}`, {
      method,
      headers: { Authorization: storage.getAdminToken() },
      ...(body !== undefined ? { body: JSON.stringify(body) } : {}),
    });

    if (res.status === 401) {
      storage.clearAdminToken();
      onUnauthorized();

      throw new Error('Unauthorized');
    }

    if (!res.ok) {
      throw new Error(`Admin API ${method} ${path}: ${res.status}`);
    }

    // POST /logout answers 200 with an empty body.
    try {
      return await res.json();
    } catch {
      return null;
    }
  }

  return {
    async login(password) {
      const res = await request('POST', '/login', { password });

      storage.setAdminToken(res.token);

      return { token: res.token, passwordNeedChange: res.passwordNeedChange };
    },

    async logout() {
      await request('POST', '/logout', null);

      storage.clearAdminToken();
    },

    getConfig() {
      return request('GET', '/config');
    },

    saveConfig(config) {
      return request('PUT', '/config', config);
    },

    // Per-section endpoints: GET/PUT /api/admin/config/<section>.
    async getSection(section) {
      assertSection(section);

      return request('GET', `/config/${section}`);
    },

    async saveSection(section, value) {
      assertSection(section);

      return request('PUT', `/config/${section}`, value);
    },

    // The MCP Server section's own endpoint: its settings are not a
    // configuration section, so they never travel through /config.
    getMcp() {
      return request('GET', '/mcp');
    },

    saveMcp(settings) {
      return request('PUT', '/mcp', settings);
    },

    // The command list the section renders: the capability catalog grouped by
    // kind, served from the surface itself so the list cannot drift from what
    // the server registers.
    getMcpCapabilities() {
      return request('GET', '/mcp/capabilities');
    },

    // Per-level endpoints: GET/PUT /api/admin/config/systems/<id>/<level>.
    async getSubSection(systemId, level) {
      assertSubLevel(level);

      return request('GET', `/config/systems/${systemId}/${level}`);
    },

    // the talkgroups level saves beside the system's blacklist: a drop and storing
    // the entry that refuses it share one request; a save naming no blacklist sends
    // sends the list it has always sent.
    async saveSubSection(systemId, level, value, blacklists) {
      assertSubLevel(level);

      const body = typeof blacklists === 'string' ? { [level]: value, blacklists } : value;

      return request('PUT', `/config/systems/${systemId}/${level}`, body);
    },

    getAlerts() {
      return request('GET', '/alerts');
    },

    // one read answers the whole dashboard snapshot; the server's 417 arrives as a
    // rejection, so the page says the read failed instead of showing an idle server.
    getStatus() {
      return request('GET', '/status');
    },

    searchLogs(options) {
      return request('POST', '/logs', options);
    },

    changePassword(currentPassword, newPassword) {
      return request('POST', '/password', { currentPassword, newPassword });
    },

    // the messages the server holds for the listeners' screens: the list arrives
    // newest send first, and the section groups it by window.
    listMessages() {
      return request('GET', '/message');
    },

    // the operator's message to the listeners: the text and the window the page read
    // from its datetime fields. The server answers the identifier it assigned, and
    // refuses a text or a window that cannot carry a message.
    sendMessage(message) {
      return request('POST', '/message', message);
    },

    // removes a message the server holds. The delete is total: a message already on
    // a listener's screen stays there until that listener answers OK.
    deleteMessage(messageId) {
      return request('DELETE', `/message/${messageId}`);
    },
  };

  function assertSection(section) {
    if (!ADMIN_CONFIG_SECTIONS.includes(section)) {
      throw new Error(`Unknown admin config section: ${section}`);
    }
  }

  function assertSubLevel(level) {
    if (!SYSTEM_SUB_LEVELS.includes(level)) {
      throw new Error(`Unknown system sub-section: ${level}`);
    }
  }
}
