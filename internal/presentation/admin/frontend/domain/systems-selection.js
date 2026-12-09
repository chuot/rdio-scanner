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

// tri-state systems/talkgroups selection: cascades check in all four directions;
// ids are business refs; indeterminate states and labels are display-only.

export function createSelectionModel(config) {
  const groups = (config.groups ?? []).map((group) => ({ id: group.id, label: group.label, checked: false }));

  const tags = (config.tags ?? []).map((tag) => ({ id: tag.id, label: tag.label, checked: false }));

  const systems = (config.systems ?? []).map((system) => ({
    id: system.systemRef,
    label: system.label,
    all: false,
    talkgroups: (system.talkgroups ?? []).map((talkgroup) => ({
      id: talkgroup.talkgroupRef,
      label: talkgroup.label,
      checked: false,
      groupIds: Array.isArray(talkgroup.groupIds)
        ? talkgroup.groupIds
        : typeof talkgroup.groupIds === 'number'
          ? [talkgroup.groupIds]
          : [],
      tagId: talkgroup.tagId ?? 0,
    })),
  }));

  return {
    all: false,
    groups,
    tags,
    systems,
    indeterminate: {
      everything: false,
      groups: groups.map(() => false),
      tags: tags.map(() => false),
      systems: systems.map(() => false),
    },
  };
}

export function setEverything(model, checked) {
  model.all = checked;

  for (const group of model.groups) group.checked = checked;
  for (const tag of model.tags) tag.checked = checked;

  eachTalkgroup(model, (talkgroup) => {
    talkgroup.checked = checked;
  });

  recompute(model);
}

export function setGroup(model, index, checked) {
  const group = model.groups[index];

  group.checked = checked;

  eachTalkgroup(model, (talkgroup) => {
    if (talkgroup.groupIds.includes(group.id)) talkgroup.checked = checked;
  });

  recompute(model);
}

export function setTag(model, index, checked) {
  const tag = model.tags[index];

  tag.checked = checked;

  eachTalkgroup(model, (talkgroup) => {
    if (talkgroup.tagId === tag.id) talkgroup.checked = checked;
  });

  recompute(model);
}

export function setSystem(model, index, checked) {
  const system = model.systems[index];

  system.all = checked;

  for (const talkgroup of system.talkgroups) talkgroup.checked = checked;

  recompute(model);
}

export function setTalkgroup(model, systemIndex, talkgroupIndex, checked) {
  model.systems[systemIndex].talkgroups[talkgroupIndex].checked = checked;

  recompute(model);
}

export function hydrateSelection(model, value) {
  if (value === '*') {
    setEverything(model, true);

    return;
  }

  if (!Array.isArray(value)) return;

  for (const entry of value) {
    const id = typeof entry === 'number' ? entry : entry?.id;

    const systemIndex = model.systems.findIndex((system) => system.id === id);

    if (systemIndex === -1) continue;

    const talkgroups = typeof entry === 'number' ? '*' : entry.talkgroups;

    if (talkgroups === '*') {
      setSystem(model, systemIndex, true);

      continue;
    }

    if (Array.isArray(talkgroups)) {
      for (const ref of talkgroups) {
        const talkgroup = model.systems[systemIndex].talkgroups.find((t) => t.id === ref);

        if (talkgroup) talkgroup.checked = true;
      }

      recompute(model);
    }
  }
}

export function emitSelection(model) {
  if (model.all === true) return '*';

  const selected = [];

  for (const system of model.systems) {
    if (system.all) {
      selected.push({ id: system.id, talkgroups: '*' });

      continue;
    }

    const checked = system.talkgroups.filter((t) => t.checked).map((t) => t.id);

    if (checked.length) selected.push({ id: system.id, talkgroups: checked });
  }

  return selected;
}

function recompute(model) {
  // talkgroups → systems
  for (const [index, system] of model.systems.entries()) {
    const on = system.talkgroups.filter((t) => t.checked).length;
    const off = system.talkgroups.length - on;

    model.indeterminate.systems[index] = !!off && !!on;

    if (system.talkgroups.length) system.all = !off && !!on;
  }

  // systems → everything
  const on = model.systems.filter((s) => s.all).length;
  const off = model.systems.length - on;

  model.indeterminate.everything = !!off && !!on;

  if (model.systems.length) model.all = !off && !!on;

  // recount group and tag indeterminate states across all systems.
  for (const [index, group] of model.groups.entries()) {
    let covered = 0;
    let uncovered = 0;

    eachTalkgroup(model, (talkgroup) => {
      if (!talkgroup.groupIds.includes(group.id)) return;

      if (talkgroup.checked) covered += 1;
      else uncovered += 1;
    });

    model.indeterminate.groups[index] = !!uncovered && !!covered;

    if (covered || uncovered) group.checked = !uncovered && !!covered;
  }

  for (const [index, tag] of model.tags.entries()) {
    let covered = 0;
    let uncovered = 0;

    eachTalkgroup(model, (talkgroup) => {
      if (talkgroup.tagId !== tag.id) return;

      if (talkgroup.checked) covered += 1;
      else uncovered += 1;
    });

    model.indeterminate.tags[index] = !!uncovered && !!covered;

    if (covered || uncovered) tag.checked = !uncovered && !!covered;
  }
}

function eachTalkgroup(model, callback) {
  for (const system of model.systems) {
    for (const talkgroup of system.talkgroups) callback(talkgroup, system);
  }
}
