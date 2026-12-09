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

// rdio-admin-login: admin login form.
// password required, form disabled while submitting, wrong password shows Invalid password,
// an unreachable server is named as such, and the form re-enables for a retry either way

import { getAdminContext } from '../../application/admin-context.js';

class RdioAdminLogin extends HTMLElement {
  connectedCallback() {
    if (this.dataset.bound) return;
    this.dataset.bound = '1';

    this.innerHTML = `
      <form class="rdio-admin-login" autocomplete="off">
        <h1>Rdio Scanner Admin</h1>
        <rdio-form-field>
          <label>Password</label>
          <input name="password" type="password" autocomplete="current-password" required autofocus />
        </rdio-form-field>
        <button type="submit" class="rdio-button">Login</button>
      </form>
    `;

    this.form = this.querySelector('form');
    this.field = this.querySelector('rdio-form-field');
    this.input = this.querySelector('input[name="password"]');

    this.form.addEventListener('submit', async (event) => {
      event.preventDefault();

      // a submit reaches the field it submits, so a login failure is announced out loud
      this.field.markReached();

      const password = this.input.value;

      if (!password) return;

      this.setDisabled(true);
      this.field.setError('');

      const result = await getAdminContext().useCases.login(password);

      if (result !== 'ok') {
        this.setDisabled(false);
        this.input.value = '';
        this.field.setError(result === 'unreachable'
          ? 'The server cannot be reached. Check that it is running.'
          : 'Invalid password');
        this.input.focus();
      }
    });
  }

  setDisabled(disabled) {
    for (const control of this.form.elements) control.disabled = disabled;
  }
}

customElements.define('rdio-admin-login', RdioAdminLogin);
