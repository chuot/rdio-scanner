// rdio-admin-message: the one thing an operator sends from the admin: a message to
// the listeners' screens. The form posts its text and optional window and says what
// the server answered. No store slice.

import { getAdminContext } from '../../application/admin-context.js';
import { showSnackbar } from '../../../../common/frontend/presentation/ui/primitives.js';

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
        <rdio-form-field>
          <label>Show from</label>
          <input name="notBefore" type="datetime-local" />
        </rdio-form-field>
        <rdio-form-field>
          <label>Show until</label>
          <input name="notAfter" type="datetime-local" />
        </rdio-form-field>
        <div class="actions">
          <button type="submit" class="rdio-button-mini rdio-message-send">Send</button>
        </div>
      </form>
    `;

    this.messageForm = this.querySelector('.rdio-message-form');
    this.messageText = this.messageForm.querySelector('textarea[name="text"]');
    this.notBefore = this.messageForm.querySelector('input[name="notBefore"]');
    this.notAfter = this.messageForm.querySelector('input[name="notAfter"]');

    this.messageForm.addEventListener('submit', (event) => {
      event.preventDefault();

      this.sendMessage();
    });
  }

  // The send is the section's one write. The window fields travel as the instants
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
    } catch {
      showSnackbar('The message was refused');
    } finally {
      this.sending = false;

      this.setDisabled(false);
    }
  }

  // the login form's own rule: the whole form waits while its send is in flight
  setDisabled(disabled) {
    for (const control of this.messageForm.elements) control.disabled = disabled;
  }
}

customElements.define('rdio-admin-message', RdioAdminMessage);