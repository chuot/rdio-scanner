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

// rdio-admin-mcp: the MCP Server section: the server's assistant surface — whether
// it answers, the key the administrator signs with, and every command it answers to.
// The switch and the key field edit the section's slice; the save bar stores both.

import './section-shell.js';
import './mcp-box.js';

import { bindSectionSlice, sectionSlice, sectionWorking, setSectionInvalid, setSectionWorking } from './section-shell.js';
import { markRequired, onFieldEdit, toggleField } from './row-builders.js';
import { generateApiKey } from '../../domain/random-generator.js';
import { mcpSettingsInvalid } from '../../domain/mcp-settings.js';
import { getAdminContext } from '../../application/admin-context.js';
import { announce, showSnackbar } from '../../../../common/frontend/presentation/ui/primitives.js';

const NAME = 'mcp';

// The title and the icon each kind's box carries. A kind the map does not name
// still renders: the kind's own name is its title, and the surface's extension
// icon stands for it.
const KINDS = {
  tool: { title: 'Tools', icon: 'build' },
  resource: { title: 'Resources', icon: 'folder' },
  'resource-template': { title: 'Resource templates', icon: 'article' },
  prompt: { title: 'Prompts', icon: 'chat' },
};

class RdioAdminMcp extends HTMLElement {
  connectedCallback() {
    if (this.dataset.bound) return;
    this.dataset.bound = '1';

    this.unsubscribe = bindSectionSlice(NAME, () => this.render());

    this.render();

    // the command list is one read of the surface's own capability catalog, so
    // the list cannot drift from what the server registers.
    this.capabilitiesRead = this.readCapabilities();
  }

  disconnectedCallback() {
    this.unsubscribe?.();
  }

  render() {
    const slice = sectionSlice(NAME);

    // an edit the element itself made does not rebuild the page: the input the
    // operator is typing in stays where their hands are.
    if (slice && slice.working === this.internalEdit) return;

    const root = document.createElement('div');
    root.className = 'rdio-admin-card mcp';

    const intro = document.createElement('p');
    intro.className = 'caption';
    intro.textContent =
      'The server answers the /mcp path for assistants. The switch decides whether it answers at all; the key is what the administrator signs with; the list below is every command the surface answers to.';

    root.append(intro);

    // without a slice there are no settings to edit: the card carries the
    // introduction and the bar, and nothing else.
    if (slice) {
      toggleField(root, 'Enabled', 'When off, the path answers as any unmatched path does and open sessions close.', !!slice.working.enabled, (checked) =>
        this.commit({ ...sectionWorking(NAME), enabled: !!checked }),
      );

      root.append(this.keyField(slice));
    }

    // the command list area: filled in place once the read answers, so a read
    // landing after a rebuild fills the rebuilt card once, not twice.
    const area = document.createElement('div');
    area.className = 'capabilities';
    root.append(area);

    this.capabilitiesArea = area;

    const bar = document.createElement('rdio-admin-section-bar');
    bar.dataset.section = NAME;
    root.append(bar);

    this.replaceChildren(root);

    this.fillCapabilities();
  }

  // The command list: one read of the endpoint that answers the surface's own
  // capability catalog. A read that cannot be answered leaves one honest
  // caption where the list would be; the rest of the section stands.
  async readCapabilities() {
    try {
      const reply = await getAdminContext().api.getMcpCapabilities();

      this.capabilityGroups = (reply?.groups ?? []).map((group) => ({
        ...group,
        title: KINDS[group.kind]?.title ?? group.kind,
        icon: KINDS[group.kind]?.icon ?? 'extension',
      }));
    } catch {
      this.capabilitiesFailed = true;
    }

    this.fillCapabilities();
  }

  // Fills the list area from what the read held: the boxes, one honest caption,
  // or nothing while the read is in flight.
  fillCapabilities() {
    const area = this.capabilitiesArea;

    if (!area) return;

    if (this.capabilitiesFailed) {
      const note = document.createElement('p');
      note.className = 'caption';
      note.textContent = 'The command list is not available.';

      area.replaceChildren(note);

      return;
    }

    const boxes = (this.capabilityGroups ?? []).map((group) => {
      const box = document.createElement('rdio-admin-mcp-box');

      box.group = group;

      // In the browser the append connects the box; the bound guard makes the
      // explicit call here safe for both worlds.
      box.connectedCallback();

      return box;
    });

    area.replaceChildren(...boxes);
  }

  // The key field: the stored key shown in the open — it is the credential the
  // call history surface answers with, not a secret to lift a mask over — a
  // control that copies it, and a control that draws a new one into the field.
  keyField(slice) {
    const field = document.createElement('rdio-form-field');

    const labelEl = document.createElement('label');
    labelEl.textContent = 'Administrator API key';

    // the required marker rides the field's own name: the section cannot be
    // saved without a key.
    markRequired(field, labelEl);

    const input = document.createElement('input');
    input.value = slice.working.adminKey ?? '';

    const copy = document.createElement('button');
    copy.type = 'button';
    copy.className = 'rdio-icon-button';
    copy.setAttribute('aria-label', 'Copy key to clipboard');
    copy.innerHTML = '<i class="material-icons" aria-hidden="true">content_copy</i>';

    const regenerate = document.createElement('button');
    regenerate.type = 'button';
    regenerate.className = 'rdio-icon-button';
    regenerate.setAttribute('aria-label', 'Regenerate key');
    regenerate.innerHTML = '<i class="material-icons" aria-hidden="true">autorenew</i>';

    regenerate.addEventListener('click', () => {
      // The key the field carries is held, so the draw answers a different one:
      // a regeneration landing on the stored key would leave the old credential
      // standing. The draw goes through the browser's crypto object — the plain-HTTP
      // address this page is reached on has no crypto.randomUUID.
      const key = generateApiKey(globalThis.crypto, [input.value]);

      if (key === null) {
        announce('Could not generate an API key.');

        return;
      }

      input.value = key;

      this.commit({ ...sectionWorking(NAME), adminKey: key });
    });

    copy.addEventListener('click', async () => {
      const value = input.value;

      // A plain HTTP address is not a secure context, and the browser gives a page on one no clipboard to write
      // into at all; the selection command on the field the key is typed into is the copy such an origin has.
      // Which way the key leaves is read off what the page can call at the moment of the press, and a refusal
      // on one way is never answered by falling to the other.
      const clipboard = navigator.clipboard;
      const write = typeof clipboard?.writeText === 'function' ? clipboard.writeText : null;

      let copied = false;

      if (value) {
        if (write) {
          try {
            await write.call(clipboard, value);

            copied = true;
          } catch {
            copied = false;
          }
        } else {
          // The command runs over the control the keyboard stands on, so the field holding the key is the one
          // put in front of it, with its whole value selected.
          input.focus();
          input.select();

          // The command answers true even when the selection it ran over covered none of the field's value, and
          // leaves the clipboard holding what it held: what makes a copy is the value the field holds and the
          // range its selection covers, not the answer the command gives.
          const ran = document.execCommand('copy');
          const wholeValue = input.selectionStart === 0 && input.selectionEnd === value.length;

          copied = ran === true && wholeValue;
        }
      }

      if (copied) {
        showSnackbar('Key copied to clipboard');

        return;
      }

      // The key is left selected, with the keyboard standing on the field that holds it, so the operator's own
      // Ctrl+C finishes a copy the page could not make.
      input.focus();
      input.select();

      const notCopied = 'Could not copy the key. It is selected — press Ctrl+C to copy it.';

      showSnackbar(notCopied);
      announce(notCopied);
    });

    const inline = document.createElement('div');
    inline.className = 'field-inline';
    inline.append(input, copy, regenerate);

    field.append(labelEl, inline);

    onFieldEdit(input, () => {
      this.commit({ ...sectionWorking(NAME), adminKey: input.value });
    });

    return field;
  }

  // the edit lands in the section's slice, and the marker keeps the rebuild from
  // pulling the page out from under the operator's hands.
  commit(working) {
    this.internalEdit = working;

    setSectionWorking(NAME, working);
    setSectionInvalid(NAME, mcpSettingsInvalid(working));
  }
}

customElements.define('rdio-admin-mcp', RdioAdminMcp);
