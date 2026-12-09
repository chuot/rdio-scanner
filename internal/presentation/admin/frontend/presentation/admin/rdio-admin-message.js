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

// rdio-admin-message: the one thing an operator sends from the admin: a message to
// the listeners' screens. The form posts its text and optional window and says what
// the server answered. Below it the section lists the messages the server holds —
// upcoming and past — each row carrying clone and delete. No store slice.

import { getAdminContext } from '../../application/admin-context.js';
import { showSnackbar } from '../../../../common/frontend/presentation/ui/primitives.js';
import { formatMonthDay, formatTime, toLocalInputValue } from '../../../../common/frontend/presentation/display-format.js';

// What a row says about its message: when it was sent, and when its window opens.
// An instant the date cannot read is left out rather than shown as a broken word.
function describeMessage(message) {
  const parts = [];

  const sent = new Date(message.sentAt);

  if (!Number.isNaN(sent.getTime())) parts.push(`Sent ${formatMonthDay(sent)} ${formatTime(sent)}`);

  if (message.notBefore) {
    const opens = new Date(message.notBefore);

    if (!Number.isNaN(opens.getTime())) parts.push(`Shows from ${formatMonthDay(opens)} ${formatTime(opens)}`);
  }

  return parts.join(' · ');
}

class RdioAdminMessage extends HTMLElement {
  connectedCallback() {
    if (this.dataset.bound) return;
    this.dataset.bound = '1';

    this.innerHTML = `
      <form class="rdio-admin-card message rdio-message-form" autocomplete="off">
        <div class="row top">
          <p>Say something to every listener's screen. The message stays until each listener answers OK.</p>
        </div>
        <rdio-form-field>
          <label>Message</label>
          <textarea name="text" rows="3" required></textarea>
        </rdio-form-field>
        <div class="field-inline">
          <rdio-form-field>
            <label>Show from</label>
            <input name="notBefore" type="datetime-local" />
          </rdio-form-field>
          <rdio-form-field>
            <label>Show until</label>
            <input name="notAfter" type="datetime-local" />
          </rdio-form-field>
        </div>
        <div class="actions">
          <button type="submit" class="rdio-button rdio-message-send">Send</button>
        </div>
      </form>
      <div class="rdio-admin-card rdio-message-list"></div>
    `;

    this.messageForm = this.querySelector('.rdio-message-form');
    this.messageText = this.messageForm.querySelector('textarea[name="text"]');
    this.notBefore = this.messageForm.querySelector('input[name="notBefore"]');
    this.notAfter = this.messageForm.querySelector('input[name="notAfter"]');
    this.messageSend = this.messageForm.querySelector('button.rdio-message-send');
    this.messageList = this.querySelector('.rdio-message-list');

    this.messageForm.addEventListener('submit', (event) => {
      event.preventDefault();

      this.sendMessage();
    });

    this.messageText.addEventListener('input', () => this.syncSendControl());

    this.messages = [];

    this.syncSendControl();

    this.refreshList();
  }

  // The control's readiness, read from the text field: nothing to send, nothing to do.
  // Every path that fills or clears the field without typing — a clone, a send answered —
  // says it again, so the control never stands lit over an empty field.
  syncSendControl() {
    this.messageSend.disabled = this.messageText.value === '';
  }

  // The list the server holds, read again after a send so the sent message joins it.
  // A read that fails leaves the list standing: the send's own answer is what the
  // operator reads, and a failed re-read says nothing about the send.
  async refreshList() {
    try {
      const reply = await getAdminContext().api.listMessages();

      this.messages = reply?.messages ?? [];
    } catch {
      return;
    }

    this.renderList();
  }

  // The list in its two groups: upcoming — the messages whose window has not
  // opened, soonest first — and past, every other message, newest send first. A
  // server that holds nothing says so in words rather than an empty frame.
  renderList() {
    const now = Date.now();
    const opensAt = (message) => (message.notBefore ? new Date(message.notBefore).getTime() : NaN);

    const upcoming = this.messages.filter((message) => opensAt(message) > now).sort((a, b) => opensAt(a) - opensAt(b));
    const past = this.messages
      .filter((message) => !(opensAt(message) > now))
      .sort((a, b) => new Date(b.sentAt).getTime() - new Date(a.sentAt).getTime());

    this.messageList.replaceChildren();

    if (!this.messages.length) {
      const empty = document.createElement('p');

      empty.className = 'caption';
      empty.textContent = 'No messages sent yet.';

      this.messageList.append(empty);

      return;
    }

    if (upcoming.length) this.messageList.append(this.buildGroup('upcoming', 'Upcoming', upcoming));
    if (past.length) this.messageList.append(this.buildGroup('past', 'Past', past));
  }

  buildGroup(name, label, messages) {
    const group = document.createElement('div');

    group.className = 'message-group';
    group.dataset.group = name;

    const heading = document.createElement('h3');

    heading.className = 'message-group-title';
    heading.textContent = label;

    const rows = document.createElement('div');

    rows.className = 'rdio-admin-rows';

    for (const message of messages) rows.append(this.buildRow(message));

    group.append(heading, rows);

    return group;
  }

  // One row of the list: the text, when it was sent or when its window opens, and
  // the two things an operator does with it — clone it into the form, or delete it.
  buildRow(message) {
    const row = document.createElement('div');

    row.className = 'rdio-admin-row rdio-message-row';
    row.dataset.messageId = message.id;

    const top = document.createElement('div');

    top.className = 'row top';

    const text = document.createElement('p');

    text.className = 'row-title message-text';
    text.textContent = message.text;

    top.append(text);

    const caption = describeMessage(message);

    if (caption) {
      const when = document.createElement('span');

      when.className = 'row-caption';
      when.textContent = caption;

      top.append(when);
    }

    // The two actions ride the row's right side as one group — the icon buttons the other
    // sections carry, the api keys' copy and the tools' delete — each naming its action for
    // a screen reader, the icon itself hidden from it. The group keeps the row's leftover
    // space out from between the two buttons: a wide row spreads its groups, never its group.
    const actions = document.createElement('div');

    actions.className = 'row-actions';

    const clone = document.createElement('button');

    clone.type = 'button';
    clone.className = 'rdio-icon-button';
    clone.setAttribute('aria-label', 'Clone message');
    clone.innerHTML = '<i class="material-icons" aria-hidden="true">content_copy</i>';
    clone.addEventListener('click', () => this.cloneMessage(message));

    const remove = document.createElement('button');

    remove.type = 'button';
    remove.className = 'rdio-icon-button';
    remove.setAttribute('aria-label', 'Delete message');
    remove.innerHTML = '<i class="material-icons" aria-hidden="true">delete</i>';
    remove.addEventListener('click', () => this.removeMessage(message));

    actions.append(clone, remove);

    top.append(actions);
    row.append(top);

    return row;
  }

  // Clone copies the message's text into the form, and only its text: a duplicated
  // message must not inherit a window the new send did not ask for. Whatever the
  // window fields held stands cleared.
  cloneMessage(message) {
    this.messageText.value = message.text ?? '';
    this.notBefore.value = '';
    this.notAfter.value = '';

    this.syncSendControl();

    showSnackbar('Message copied to the form');
  }

  // Delete removes the message from the list once the server has answered, and says
  // what the server answered. A delete in flight holds the others, the way a send
  // in flight holds the form.
  async removeMessage(message) {
    if (this.deleting) return;

    this.deleting = true;

    try {
      await getAdminContext().api.deleteMessage(message.id);

      this.messages = this.messages.filter((held) => held.id !== message.id);

      this.renderList();

      showSnackbar('Message deleted');
    } catch {
      showSnackbar('The delete was refused');
    } finally {
      this.deleting = false;
    }
  }

  // The send is the form's one write. The window fields travel as the instants
  // they name, the way the access row reads its expiration field; the server owns the
  // rules — a text or a window that cannot carry a message is refused there — so a
  // refusal is said here, and the text stands for the correction. A send in flight
  // holds the controls, so no second send goes beside it.
  async sendMessage() {
    if (this.sending) return;

    this.sending = true;

    const body = { text: this.messageText.value };

    const notBefore = this.notBefore.value ? new Date(this.notBefore.value).toISOString() : null;
    const notAfter = this.notAfter.value ? new Date(this.notAfter.value).toISOString() : null;

    if (notBefore) body.notBefore = notBefore;
    if (notAfter) body.notAfter = notAfter;

    this.setDisabled(true);

    try {
      await getAdminContext().api.sendMessage(body);

      showSnackbar('Message sent to listeners');

      this.messageText.value = '';
      this.notBefore.value = '';
      this.notAfter.value = '';

      this.refreshList();
    } catch {
      showSnackbar('The message was refused');
    } finally {
      this.sending = false;

      this.setDisabled(false);
      this.syncSendControl();
    }
  }

  // the login form's own rule: the whole form waits while its send is in flight
  setDisabled(disabled) {
    for (const control of this.messageForm.elements) control.disabled = disabled;
  }
}

customElements.define('rdio-admin-message', RdioAdminMessage);
