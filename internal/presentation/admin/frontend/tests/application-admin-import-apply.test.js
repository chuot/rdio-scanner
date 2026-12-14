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

// the tools csv import applies itself: one click stores the groups and tags the
// csv introduces, then the merged level list the server already holds plus the
// imported rows, through the section and per-level endpoints.

import test from 'node:test';
import assert from 'node:assert/strict';

import { createAdminUseCases } from '../application/admin-use-cases.js';
import { createStore } from '../../../common/frontend/application/store.js';

function storedConfig() {
  return {
    groups: [{ id: 1, label: 'Dispatch' }],
    tags: [{ id: 2, label: 'Tag' }],
    systems: [
      {
        id: 1,
        label: 'Metro',
        order: 1,
        sites: [{ id: 5, label: 'East', siteRef: 77, order: 1 }],
        talkgroups: [{ id: 10, label: 'Ground', talkgroupRef: 1514, talkgroup: 5, groupIds: [1], tagId: 2 }],
        units: [{ id: 20, label: 'Car 1', unitRef: 1001, order: 1 }],
      },
      {
        id: 2,
        label: 'Harbour',
        order: 2,
        sites: [],
        talkgroups: [],
        units: [],
      },
    ],
  };
}

// reject: the section or level names whose save rejects, standing in for the
// server's 400/417 on that stage.
// config: the stored configuration the reads answer with.
// seq: the ids the groups and tags tables assign next, standing in for the
// server's counters. A counter runs past the rows a section still holds once
// rows were deleted: the highest stored id and the next assigned id part ways,
// and a client guessing from what it holds guesses wrong.
function fakeApi({ reject = [], config = storedConfig(), seq = {} } = {}) {
  const calls = [];

  const denied = (name) => {
    if (!reject.includes(name)) return false;

    throw new Error(`${name} rejected`);
  };

  const guess = (rows) => rows.reduce((prev, row) => (typeof row.id === 'number' && row.id >= prev ? row.id + 1 : prev), 1);

  const database = {
    groups: { rows: structuredClone(config.groups ?? []), counter: seq.groups ?? guess(config.groups ?? []) },
    tags: { rows: structuredClone(config.tags ?? []), counter: seq.tags ?? guess(config.tags ?? []) },
  };

  return {
    calls,

    async getConfig() {
      return { config: structuredClone(config), docker: false, passwordNeedChange: false };
    },

    async getAlerts() {
      return {};
    },

    // the server's id rule: a row naming a stored id updates that row and keeps
    // its id; a row the server does not know is inserted, and the table's
    // counter names it — the counter never runs back to a deleted row's id.
    // The answer is the section as stored, ids and all.
    async saveSection(section, value) {
      calls.push(['saveSection', section, structuredClone(value)]);

      denied(section);

      const table = database[section];

      if (!table) return structuredClone(value);

      const stored = [];

      for (const row of value) {
        const match = table.rows.find((held) => held.id === row.id);

        if (match) {
          stored.push({ ...match, ...row, id: match.id });
        } else {
          stored.push({ ...row, id: table.counter++ });
        }
      }

      table.rows = stored;

      return structuredClone(stored);
    },

    async saveSubSection(systemId, level, value, blacklists) {
      calls.push(['saveSubSection', systemId, level, structuredClone(value), blacklists ?? null]);

      denied(level);

      return structuredClone(value);
    },
  };
}

function setup(options) {
  const store = createStore({
    auth: { authenticated: true, docker: false, passwordNeedChange: false },
    config: null,
    todos: [],
    alerts: {},
  });

  const api = fakeApi(options);

  const useCases = createAdminUseCases({
    api,
    storage: { getAdminToken: () => 'jwt-1', setAdminToken() {}, clearAdminToken() {} },
    createSocket: () => ({ subscribe() {}, connect() {}, close() {} }),
    store,
  });

  return { store, api, useCases };
}

test('the talkgroups import stores groups, then tags, then the merged talkgroups in one step', async () => {
  const { store, api, useCases } = setup();

  await useCases.loadConfig();

  // columns: id, frequency, label, -, name, tag, group. Row A reuses the stored
  // group; row B introduces the group and the tag its own label names.
  const rows = [
    ['1514', '460', 'Ground', '-', 'Command', '', 'Dispatch'],
    ['1516', '461', 'Tower', '-', 'Base', 'North', 'North'],
  ];

  const result = await useCases.importCsv('talkgroups', 1, rows);

  assert.deepEqual(result, { applied: true });

  assert.deepEqual(api.calls, [
    // the introduced rows go out without the id the client guessed; the server
    // names them, and its names are none of the client's business until it reads
    // them back.
    ['saveSection', 'groups', [{ id: 1, label: 'Dispatch' }, { id: 0, label: 'North' }]],
    ['saveSection', 'tags', [{ id: 2, label: 'Tag' }, { id: 0, label: 'North' }]],
    [
      'saveSubSection',
      1,
      'talkgroups',
      [
        { talkgroupRef: 1516, label: 'Tower', name: 'Base', groupIds: [2], tagId: 3 },
        { talkgroupRef: 1514, label: 'Ground', name: 'Command', groupIds: [1], tagId: undefined },
        { id: 10, label: 'Ground', talkgroupRef: 1514, order: 5, groupIds: [1], tagId: 2 },
      ],
      null,
    ],
  ]);

  // The saved talkgroups re-seed the sub-slice and the systems config: the rows
  // then behave as stored rows.
  const slice = store.getState()['subsection:talkgroups:1'];

  assert.equal(slice.dirty, false);
  assert.equal(slice.conflict, false);
  assert.equal(slice.working.length, 3);
  assert.equal(slice.working[0].talkgroupRef, 1516);

  assert.equal(store.getState().config.systems[0].talkgroups.length, 3);

  const groups = store.getState()['section:groups'];

  assert.equal(groups.dirty, false);
  assert.equal(groups.working.length, 2);

  assert.equal(store.getState().config.groups.length, 2);
  assert.equal(store.getState().config.tags.length, 2);
});

test('the talkgroups import under the trunk recorder style stores the mapped rows in one step', async () => {
  const { store, api, useCases } = setup();

  await useCases.loadConfig();

  // columns: Decimal, Hex, Mode, Alpha Tag, Description, Tag, Category, Priority.
  // The trunk recorder style reads the label from Alpha Tag and the description
  // into the talkgroup's name; the group and the tag it introduces are new.
  const rows = [
    ['2345', '0925', 'FDMA', 'County Fire', 'County Fire Dispatch', 'Fire', 'Fire Dept', '7'],
  ];

  const result = await useCases.importCsv('talkgroups', 1, rows, 'trunk-recorder');

  assert.deepEqual(result, { applied: true });

  assert.deepEqual(api.calls, [
    // the introduced rows go out without a guessed id; the server names them.
    ['saveSection', 'groups', [{ id: 1, label: 'Dispatch' }, { id: 0, label: 'Fire Dept' }]],
    ['saveSection', 'tags', [{ id: 2, label: 'Tag' }, { id: 0, label: 'Fire' }]],
    [
      'saveSubSection',
      1,
      'talkgroups',
      [
        { talkgroupRef: 2345, label: 'County Fire', name: 'County Fire Dispatch', groupIds: [2], tagId: 3 },
        { id: 10, label: 'Ground', talkgroupRef: 1514, order: 5, groupIds: [1], tagId: 2 },
      ],
      null,
    ],
  ]);

  // the imported row lands first, ahead of the stored one.
  assert.equal(store.getState().config.systems[0].talkgroups.length, 2);
  assert.equal(store.getState().config.systems[0].talkgroups[0].label, 'County Fire');
});

test('the talkgroups import after deletions references the ids the server assigned, not the ones it guessed', async () => {
  // every group and tag deleted, then a csv that introduces one group and one
  // tag. The client's empty collections guess id 1 for both; the server's
  // counters run past the deleted rows and assign 7 and 10. The guessed ids
  // name nothing the server stored, so the merged rows must carry the assigned
  // ones or the level save fails on the foreign keys.
  const { store, api, useCases } = setup({
    config: {
      groups: [],
      tags: [],
      systems: [{ id: 1, label: 'SERAM', order: 1, sites: [], talkgroups: [], units: [] }],
    },
    seq: { groups: 7, tags: 10 },
  });

  await useCases.loadConfig();

  // trunk recorder columns: Decimal, Hex, Mode, Alpha Tag, Description, Tag, Category, Priority.
  const rows = [['60040', 'ea88', 'D', 'GENERAL', 'SERAM General', 'Fire Dispatch', 'Fire', '1']];

  const result = await useCases.importCsv('talkgroups', 1, rows, 'trunk-recorder');

  assert.deepEqual(result, { applied: true });

  // the introduced rows go out without a guessed id; the server names them.
  assert.deepEqual(api.calls[0], ['saveSection', 'groups', [{ id: 0, label: 'Fire' }]]);
  assert.deepEqual(api.calls[1], ['saveSection', 'tags', [{ id: 0, label: 'Fire Dispatch' }]]);

  // the merged row references the ids the server assigned, not the guessed ones.
  assert.deepEqual(api.calls[2], [
    'saveSubSection',
    1,
    'talkgroups',
    [{ talkgroupRef: 60040, label: 'GENERAL', name: 'SERAM General', groupIds: [7], tagId: 10 }],
    null,
  ]);

  // the re-seeded config holds the assigned ids, and the stored row agrees.
  assert.deepEqual(store.getState().config.groups, [{ id: 7, label: 'Fire' }]);
  assert.deepEqual(store.getState().config.tags, [{ id: 10, label: 'Fire Dispatch' }]);

  const storedRow = store.getState().config.systems[0].talkgroups[0];

  assert.equal(storedRow.talkgroupRef, 60040);
  assert.deepEqual(storedRow.groupIds, [7]);
  assert.equal(storedRow.tagId, 10);
});

test('the units import stores the merged units in one step', async () => {
  const { store, api, useCases } = setup();

  await useCases.loadConfig();

  // columns: id, label. Imported rows append in CSV order with 1-based order.
  const rows = [
    ['1002', 'Car 2'],
    ['1003', 'Car 3'],
  ];

  const result = await useCases.importCsv('units', 1, rows);

  assert.deepEqual(result, { applied: true });

  // one request, the stored rows plus the imported rows; no groups or tags save,
  // the units import introduces neither.
  assert.deepEqual(api.calls, [
    [
      'saveSubSection',
      1,
      'units',
      [
        { id: 20, label: 'Car 1', unitRef: 1001, order: 1 },
        { unitRef: 1002, label: 'Car 2', order: 1 },
        { unitRef: 1003, label: 'Car 3', order: 2 },
      ],
      null,
    ],
  ]);

  const slice = store.getState()['subsection:units:1'];

  assert.equal(slice.dirty, false);
  assert.equal(slice.working.length, 3);
  assert.equal(slice.working[1].label, 'Car 2');

  assert.equal(store.getState().config.systems[0].units.length, 3);
});

test('the import refuses while the target level holds unsaved edits', async () => {
  const { store, api, useCases } = setup();

  await useCases.loadConfig();

  useCases.setSubSectionWorking('talkgroups', 1, [{ id: 10, label: 'Renamed', talkgroupRef: 1514, order: 5, groupIds: [1], tagId: 2 }]);

  const refused = await useCases.importCsv('talkgroups', 1, [['1514', '460', 'Ground', '-', 'Command', '', 'Dispatch']]);

  assert.deepEqual(refused, { applied: false, pending: ['talkgroups'] });

  useCases.discardSubSection('talkgroups', 1);

  useCases.setSubSectionWorking('units', 1, [{ id: 20, label: 'Renamed', unitRef: 1001, order: 1 }]);

  const refusedUnits = await useCases.importCsv('units', 1, [['1002', 'Car 2']]);

  assert.deepEqual(refusedUnits, { applied: false, pending: ['units'] });

  // nothing was stored, and the unsaved edits survive the refusal.
  assert.deepEqual(api.calls, []);

  const units = store.getState()['subsection:units:1'];

  assert.equal(units.dirty, true);
  assert.equal(units.working[0].label, 'Renamed');
});

test('the talkgroups import refuses while groups or tags hold unsaved edits', async () => {
  const { api, useCases } = setup();

  await useCases.loadConfig();

  const rows = [['1514', '460', 'Ground', '-', 'Command', '', 'Dispatch']];

  useCases.setSectionWorking('groups', [{ id: 1, label: 'Renamed' }]);

  assert.deepEqual(await useCases.importCsv('talkgroups', 1, rows), { applied: false, pending: ['groups'] });

  useCases.setSectionInvalid('tags', true);

  assert.deepEqual(await useCases.importCsv('talkgroups', 1, rows), { applied: false, pending: ['groups', 'tags'] });

  assert.deepEqual(api.calls, []);
});

test('a level slice that was never seeded counts as clean', async () => {
  const store = createStore({
    auth: { authenticated: true, docker: false, passwordNeedChange: false },
    config: null,
    todos: [],
    alerts: {},
  });

  const api = fakeApi();

  const useCases = createAdminUseCases({
    api,
    storage: { getAdminToken: () => 'jwt-1', setAdminToken() {}, clearAdminToken() {} },
    createSocket: () => ({ subscribe() {}, connect() {}, close() {} }),
    store,
  });

  // the config arrives without a load, so no section or sub-slice exists yet.
  store.setState({ config: storedConfig() });

  const result = await useCases.importCsv('units', 1, [['1002', 'Car 2']]);

  assert.deepEqual(result, { applied: true });

  assert.deepEqual(api.calls, [
    [
      'saveSubSection',
      1,
      'units',
      [
        { id: 20, label: 'Car 1', unitRef: 1001, order: 1 },
        { unitRef: 1002, label: 'Car 2', order: 1 },
      ],
      null,
    ],
  ]);
});

test('a rejected groups save stores nothing and names the stage', async () => {
  const { store, api, useCases } = setup({ reject: ['groups'] });

  await useCases.loadConfig();

  const rows = [['1514', '460', 'Ground', '-', 'Command', '', 'Dispatch']];

  const result = await useCases.importCsv('talkgroups', 1, rows);

  assert.deepEqual(result, { applied: false, stage: 'groups', stored: [] });

  // the sequence stops at the rejected stage: tags and the level are never reached.
  assert.deepEqual(api.calls, [['saveSection', 'groups', [{ id: 1, label: 'Dispatch' }]]]);

  // the store keeps what the server held.
  assert.equal(store.getState().config.groups.length, 1);
  assert.equal(store.getState()['subsection:talkgroups:1'].working.length, 1);
});

test('a rejected tags save reports the groups already stored', async () => {
  const { store, api, useCases } = setup({ reject: ['tags'] });

  await useCases.loadConfig();

  const rows = [
    ['1514', '460', 'Ground', '-', 'Command', '', 'Dispatch'],
    ['1516', '461', 'Tower', '-', 'Base', 'North', 'North'],
  ];

  const result = await useCases.importCsv('talkgroups', 1, rows);

  assert.deepEqual(result, { applied: false, stage: 'tags', stored: ['groups'] });

  assert.deepEqual(
    api.calls.map(([name, target]) => [name, target]),
    [
      ['saveSection', 'groups'],
      ['saveSection', 'tags'],
    ],
  );

  // the groups stage is stored and re-seeded; the level was never reached.
  assert.equal(store.getState().config.groups.length, 2);
  assert.equal(store.getState()['section:groups'].dirty, false);
  assert.equal(store.getState()['subsection:talkgroups:1'].working.length, 1);
});

test('a rejected talkgroups save reports the groups and tags already stored', async () => {
  const { store, api, useCases } = setup({ reject: ['talkgroups'] });

  await useCases.loadConfig();

  const rows = [
    ['1514', '460', 'Ground', '-', 'Command', '', 'Dispatch'],
    ['1516', '461', 'Tower', '-', 'Base', 'North', 'North'],
  ];

  const result = await useCases.importCsv('talkgroups', 1, rows);

  assert.deepEqual(result, { applied: false, stage: 'talkgroups', stored: ['groups', 'tags'] });

  assert.deepEqual(
    api.calls.map(([name, target]) => [name, target]),
    [
      ['saveSection', 'groups'],
      ['saveSection', 'tags'],
      ['saveSubSection', 1],
    ],
  );

  // the groups and tags stages are stored; the level keeps the rows it held.
  assert.equal(store.getState().config.groups.length, 2);
  assert.equal(store.getState().config.tags.length, 2);
  assert.equal(store.getState()['subsection:talkgroups:1'].working.length, 1);
  assert.equal(store.getState()['subsection:talkgroups:1'].dirty, false);
});
