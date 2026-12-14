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

// admin use-cases: login/logout, session lifecycle, config socket, per-section.
// each section is a `section:<name>` slice: baseline, working, dirty, invalid.

import { computeTodos } from '../domain/todos.js';
import { normalizeDirwatchRow } from '../domain/dirwatch.js';
import { importTalkgroups, importUnits } from '../domain/csv-import.js';
import { blacklistsTextInvalid } from '../domain/systems-validation.js';
import { mcpSettingsInvalid } from '../domain/mcp-settings.js';
import { appendBlacklistsEntry } from '../domain/blacklists.js';
import {
  ADMIN_CONFIG_SECTIONS,
  SYSTEM_SUB_LEVELS,
  createSectionWorkingCopy,
  createSubSectionWorkingCopy,
  serializeSection,
  serializeSubSection,
} from '../../../common/frontend/domain/config.js';
import { deepEqual } from '../../../common/frontend/application/store.js';

const sliceKey = (name) => `section:${name}`;

const subSliceKey = (level, systemId) => `subsection:${level}:${systemId}`;

// the blacklist edited by a talkgroups section travels as its own keyed slice.
const blacklistsSliceKey = (systemId) => `blacklists:${systemId}`;

// the stored dirwatch delay sits below the section minimum; the loader applies the
// section's own clamp, so a saved row reads valid and unchanged. Others load.
function loadSectionRows(name, rows) {
  return name === 'dirwatch' && rows ? rows.map(normalizeDirwatchRow) : rows;
}

function freshSectionState(name, baseline) {
  return {
    baseline,
    working: createSectionWorkingCopy(name, baseline),
    dirty: false,
    invalid: false,
    conflict: false,
  };
}

function freshSubState(level, systemId, baseline) {
  return {
    baseline,
    working: createSubSectionWorkingCopy(level, baseline),
    dirty: false,
    invalid: false,
    conflict: false,
  };
}

function freshBlacklistsState(systemId, baseline) {
  const text = baseline ?? '';

  return {
    systemId,
    baseline: text,
    working: text,
    dirty: false,
    invalid: blacklistsTextInvalid(text),
    conflict: false,
  };
}

// The MCP Server section's settings: its own endpoint, not the configuration
// snapshot, so the slice starts from the section's own read and the invalid flag
// follows the one rule about the key.
function freshMcpState(settings) {
  return {
    baseline: settings,
    working: structuredClone(settings ?? null),
    dirty: false,
    invalid: mcpSettingsInvalid(settings),
    conflict: false,
  };
}

export function createAdminUseCases({ api, storage, createSocket, store }) {
  let socket = null;

  function setAuth(patch) {
    store.setState({ auth: { ...store.getState().auth, ...patch } });
  }

  // asks the owning section to show the control a todo names; one-shot request.
  function focusControl(section, control) {
    store.setState({ focus: { section, control } });
  }

  function clearFocus() {
    store.setState({ focus: null });
  }

  function openSocket() {
    if (socket) return;

    const token = storage.getAdminToken();
    if (!token) return;

    socket = createSocket(token);

    socket.subscribe((event) => {
      if (event.type === 'config') {
        applyConfig(event.config);

        // a save changes what the server runs; the dashboard shows that, so it
        // reloads.
        loadStatus();
      }

      if (event.type === 'unauthorized') sessionExpired();
    });

    socket.connect();
  }

  function closeSocket() {
    if (!socket) return;

    socket.close();
    socket = null;
  }

  function applyConfig(config) {
    const todos = computeTodos(config, {
      passwordNeedChange: store.getState().auth.passwordNeedChange,
    });

    const patch = { config, todos };

    for (const name of ADMIN_CONFIG_SECTIONS) {
      const key = sliceKey(name);
      const current = store.getState()[key];
      const baseline = loadSectionRows(name, config?.[name] ?? null);

      if (current && (current.dirty || current.conflict)) {
        // Local edits are preserved; the section is flagged as a conflict
        // unless the pushed value happens to match the working copy.
        const dirty = !deepEqual(current.working, baseline);

        patch[key] = { ...current, baseline, dirty, conflict: dirty };
      } else {
        patch[key] = freshSectionState(name, baseline);
      }
    }

    // every system level gets its own slice, plus one for its talkgroups blacklist.
    for (const system of config?.systems ?? []) {
      for (const level of SYSTEM_SUB_LEVELS) {
        const key = subSliceKey(level, system.id);
        const current = store.getState()[key];
        const baseline = system[level] ?? null;

        if (current && (current.dirty || current.conflict)) {
          const dirty = !deepEqual(current.working, baseline);

          patch[key] = { ...current, baseline, dirty, conflict: dirty };
        } else {
          patch[key] = freshSubState(level, system.id, baseline);
        }
      }

      patch[blacklistsSliceKey(system.id)] = blacklistsState(system, store.getState()[blacklistsSliceKey(system.id)]);
    }

    store.setState(patch);
  }

  // a systems save re-seeds blacklist slices: untouched slices follow stored text,
  // an edited slice conflicts.
  function blacklistsState(system, current) {
    const baseline = system.blacklists ?? '';

    if (current && (current.dirty || current.conflict)) {
      const dirty = current.working !== baseline;

      return { ...current, baseline, dirty, conflict: dirty };
    }

    return freshBlacklistsState(system.id, baseline);
  }

  function updateSectionAndConfig(name, baseline) {
    const loaded = loadSectionRows(name, baseline);
    const patch = { [sliceKey(name)]: freshSectionState(name, loaded) };

    if (name === 'systems') {
      for (const system of loaded ?? []) {
        const key = blacklistsSliceKey(system.id);

        patch[key] = blacklistsState(system, store.getState()[key]);
      }
    }

    const config = store.getState().config;

    if (config) patch.config = { ...config, [name]: loaded };

    store.setState(patch);
  }

  async function loadConfig() {
    try {
      const res = await api.getConfig();

      setAuth({ docker: !!res.docker, passwordNeedChange: !!res.passwordNeedChange });

      applyConfig(res.config);

      let alerts = {};

      try {
        alerts = (await api.getAlerts()) ?? {};
      } catch {
        // alert audition degrades to no sequences
      }

      store.setState({ alerts });

      return res.config;
    } catch {
      // 401 handling already ended the session through the api adapter;
      // other failures leave the panel usable with an empty config.
      return null;
    }
  }

  // The MCP Server settings read: the section edits through its own endpoint
  // because the config socket never pushes it. A failed read leaves the section
  // without a slice, the way a failed config read leaves the sections empty.
  async function loadMcp() {
    try {
      store.setState({ [sliceKey('mcp')]: freshMcpState(await api.getMcp()) });
    } catch {
      // 401 handling already ended the session through the api adapter;
      // other failures leave the section unrendered.
    }
  }

  // the dashboard's live status snapshot; one read at a
  // time.
  let statusRead = null;

  async function loadStatus() {
    if (statusRead) return statusRead;

    statusRead = (async () => {
      const held = store.getState().status ?? { snapshot: null, failed: false, fetchedAt: null };

      try {
        const snapshot = await api.getStatus();

        // fetchedAt is the instant the server says it read: the only honest stamp.
        const status = { snapshot, failed: false, fetchedAt: snapshot?.server?.now ?? null };

        store.setState({ status });

        return status;
      } catch {
        // a failed read keeps the held numbers, marked failed: dropping them loses them
        // actionable data, and unmarked they would read as current.
        const status = { ...held, failed: true };

        store.setState({ status });

        return status;
      } finally {
        statusRead = null;
      }
    })();

    return statusRead;
  }

  function sessionExpired() {
    storage.clearAdminToken();

    closeSocket();

    setAuth({ authenticated: false });
  }

  async function boot() {
    if (!storage.getAdminToken()) {
      setAuth({ authenticated: false });

      return false;
    }

    setAuth({ authenticated: true });

    openSocket();

    const config = await loadConfig();

    if (config === null) {
      sessionExpired();
    } else {
      await loadMcp();
    }

    return store.getState().auth.authenticated;
  }

  async function login(password) {
    if (!password) return 'invalid';

    try {
      const res = await api.login(password);

      setAuth({ authenticated: true, passwordNeedChange: !!res.passwordNeedChange });

      openSocket();

      await loadConfig();

      await loadMcp();

      return 'ok';
    } catch (error) {
      // a TypeError never reached the server; Unauthorized is a wrong password or limit
      // the message must say which, or it is false.
      return error instanceof TypeError ? 'unreachable' : 'invalid';
    }
  }

  async function logout() {
    try {
      await api.logout();
    } catch {
      // the token is being dropped anyway
    }

    sessionExpired();

    return true;
  }

  // --- per-section editing state ------------------------------------------

  function setSectionWorking(name, value) {
    const current = store.getState()[sliceKey(name)];
    if (!current) return;

    const dirty = !deepEqual(value, current.baseline);

    store.setState({ [sliceKey(name)]: { ...current, working: value, dirty } });
  }

  function setSectionInvalid(name, invalid) {
    const current = store.getState()[sliceKey(name)];
    if (!current) return;

    store.setState({ [sliceKey(name)]: { ...current, invalid } });
  }

  async function saveSection(name) {
    const current = store.getState()[sliceKey(name)];

    if (!current || current.invalid) return false;

    try {
      // The MCP section saves through its own endpoint: the server answers with
      // the settings it stored, and the slice takes them whole.
      if (name === 'mcp') {
        store.setState({ [sliceKey(name)]: freshMcpState(await api.saveMcp(current.working)) });

        return true;
      }

      const saved = await api.saveSection(name, serializeSection(name, current.working));

      updateSectionAndConfig(name, saved);

      return true;
    } catch {
      // 401 already ended the session; 400/417 keep the dirty working copy.
      return false;
    }
  }

  async function reloadSection(name) {
    try {
      if (name === 'mcp') {
        store.setState({ [sliceKey(name)]: freshMcpState(await api.getMcp()) });

        return true;
      }

      const value = await api.getSection(name);

      updateSectionAndConfig(name, value);

      return true;
    } catch {
      return false;
    }
  }

  function discardSection(name) {
    const current = store.getState()[sliceKey(name)];
    if (!current) return;

    store.setState({
      [sliceKey(name)]: {
        ...current,
        working: createSectionWorkingCopy(name, current.baseline),
        dirty: false,
        invalid: false,
        conflict: false,
      },
    });
  }

  function updateSubSectionAndConfig(level, systemId, baseline, blacklists) {
    const key = subSliceKey(level, systemId);

    const patch = { [key]: freshSubState(level, systemId, baseline) };

    if (blacklists !== undefined) {
      const current = store.getState()[blacklistsSliceKey(systemId)];

      patch[blacklistsSliceKey(systemId)] = {
        ...current,
        baseline: blacklists,
        working: blacklists,
        dirty: false,
        invalid: blacklistsTextInvalid(blacklists),
        conflict: false,
      };
    }

    const config = store.getState().config;

    if (config) {
      patch.config = {
        ...config,
        systems: (config.systems ?? []).map((system) => (system.id === systemId ? { ...system, [level]: baseline } : system)),
      };

      if (blacklists !== undefined) {
        patch.config.systems = patch.config.systems.map((system) => (system.id === systemId ? { ...system, blacklists } : system));
      }
    }

    // a level save that changes a blacklist must leave Systems holding the server list
    // server's new list, baseline and working copy, or its next save overwrites it.
    const systems = store.getState()[sliceKey('systems')];

    if (systems && blacklists !== undefined) {
      const carried = (rows) => (rows ?? []).map((system) => (system.id === systemId ? { ...system, blacklists } : system));

      const baseline = carried(systems.baseline);
      const working = carried(systems.working);

      patch[sliceKey('systems')] = {
        ...systems,
        baseline,
        working,
        dirty: !deepEqual(working, baseline),
      };
    }

    store.setState(patch);
  }

  function setSubSectionWorking(level, systemId, value) {
    const current = store.getState()[subSliceKey(level, systemId)];
    if (!current) return;

    const dirty = !deepEqual(value, current.baseline);

    store.setState({ [subSliceKey(level, systemId)]: { ...current, working: value, dirty } });
  }

  function setSubSectionInvalid(level, systemId, invalid) {
    const current = store.getState()[subSliceKey(level, systemId)];
    if (!current) return;

    store.setState({ [subSliceKey(level, systemId)]: { ...current, invalid } });
  }

  async function saveSubSection(level, systemId) {
    const current = store.getState()[subSliceKey(level, systemId)];

    if (!current || current.invalid) return false;

    // dropping a talkgroup and storing the entry that refuses it: one request.
    const blacklists = level === 'talkgroups' ? store.getState()[blacklistsSliceKey(systemId)] : null;

    if (blacklists?.invalid) return false;

    try {
      const saved = await api.saveSubSection(systemId, level, serializeSubSection(level, current.working), blacklists?.working);

      updateSubSectionAndConfig(level, systemId, saved, blacklists?.working);

      return true;
    } catch {
      // 401 already ended the session; 400/404/417 keep the dirty working copy.
      return false;
    }
  }

  async function reloadSubSection(level, systemId) {
    try {
      const value = await api.getSubSection(systemId, level);

      // reload starts from the last save's text, not the working copy.
      updateSubSectionAndConfig(level, systemId, value, store.getState()[blacklistsSliceKey(systemId)]?.baseline);

      return true;
    } catch {
      return false;
    }
  }

  function discardSubSection(level, systemId) {
    const current = store.getState()[subSliceKey(level, systemId)];
    if (!current) return;

    const patch = {
      [subSliceKey(level, systemId)]: {
        ...current,
        working: createSubSectionWorkingCopy(level, current.baseline),
        dirty: false,
        invalid: false,
        conflict: false,
      },
    };

    // the added entry is part of the same unsaved change: Discard removes it too.
    if (level === 'talkgroups') {
      const key = blacklistsSliceKey(systemId);
      const blacklists = store.getState()[key];

      if (blacklists) {
        patch[key] = {
          ...blacklists,
          working: blacklists.baseline,
          dirty: false,
          invalid: blacklistsTextInvalid(blacklists.baseline),
          conflict: false,
        };
      }
    }

    store.setState(patch);
  }

  function setBlacklistsWorking(systemId, value) {
    const current = store.getState()[blacklistsSliceKey(systemId)];
    if (!current) return;

    const text = value ?? '';

    store.setState({
      [blacklistsSliceKey(systemId)]: {
        ...current,
        working: text,
        dirty: text !== current.baseline,
        invalid: blacklistsTextInvalid(text),
      },
    });
  }

  // the entry joins the blacklist, the row leaves talkgroups: one save stores both.
  function blacklistTalkgroup(systemId, talkgroupRef) {
    const current = store.getState()[blacklistsSliceKey(systemId)];

    setBlacklistsWorking(systemId, appendBlacklistsEntry(current?.working, talkgroupRef));
  }

  // The Tools CSV import applies itself: the groups and tags the CSV introduces
  // go to their section endpoints first — the talkgroups reference them — then
  // the merged list, the rows the system holds plus the imported rows, goes to
  // the target level's endpoint. The merged list is built after those two saves,
  // against the config their answers re-seeded: the server names the introduced
  // rows, and its names run past deleted rows' ids, so the ids a client guesses
  // from what it holds reference nothing the server stored. The talkgroups style
  // selects which columns the rows feed; the units import ignores it. A working
  // copy holding unsaved edits that the import would overwrite refuses it: the
  // merged list is built from what the server holds, and the re-seed after the
  // save would discard the rest.
  async function importCsv(kind, systemId, rows, style) {
    const level = kind === 'talkgroups' ? 'talkgroups' : 'units';

    const held = (slice) => {
      const current = store.getState()[slice];

      return current && (current.dirty || current.invalid || current.conflict);
    };

    const pending = [];

    if (kind === 'talkgroups') {
      if (held(sliceKey('groups'))) pending.push('groups');
      if (held(sliceKey('tags'))) pending.push('tags');
    }

    if (held(subSliceKey(level, systemId))) pending.push(level);

    if (pending.length > 0) return { applied: false, pending };

    const config = store.getState().config;
    const system = (config?.systems ?? []).find((s) => s.id === systemId);

    const planned = kind === 'talkgroups' ? importTalkgroups(config, system, rows, style) : importUnits(config, system, rows);

    const stored = [];

    if (kind === 'talkgroups') {
      for (const name of ['groups', 'tags']) {
        try {
          // the rows the csv introduces go out without the id the client guessed:
          // the server names them, and a guessed id that names a stored row would
          // rewrite that row instead of inserting a new one.
          const existing = new Set((config[name] ?? []).map((row) => row.label));

          const payload = planned[name].map((row) => (existing.has(row.label) ? row : { ...row, id: 0 }));

          updateSectionAndConfig(name, await api.saveSection(name, payload));

          stored.push(name);
        } catch {
          // 401 already ended the session; 400/417 leave the later stages unsent.
          return { applied: false, stage: name, stored };
        }
      }
    }

    const applied = kind === 'talkgroups' ? importTalkgroups(store.getState().config, system, rows, style) : planned;

    const merged = applied.systems.find((s) => s.id === systemId)[level];

    try {
      // the level request names no blacklist: the stored text is left alone.
      updateSubSectionAndConfig(level, systemId, await api.saveSubSection(systemId, level, serializeSubSection(level, merged)));
    } catch {
      return { applied: false, stage: level, stored };
    }

    return { applied: true };
  }

  async function changePassword(currentPassword, newPassword) {
    try {
      const res = await api.changePassword(currentPassword, newPassword);

      setAuth({ passwordNeedChange: !!res?.passwordNeedChange });

      return true;
    } catch {
      return false;
    }
  }

  return {
    boot,
    login,
    logout,
    sessionExpired,
    loadConfig,
    loadStatus,
    changePassword,
    setSectionWorking,
    setSectionInvalid,
    saveSection,
    reloadSection,
    discardSection,
    setSubSectionWorking,
    setSubSectionInvalid,
    setBlacklistsWorking,
    blacklistTalkgroup,
    importCsv,
    saveSubSection,
    reloadSubSection,
    discardSubSection,
    focusControl,
    clearFocus,
  };
}
