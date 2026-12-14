import Alpine from 'alpinejs';
import {
  api,
  i18n,
} from '../main.js';
import * as u from '../utils.js';

// profileView is the logged in user's own profile page.
function profileView() {
  const user = window._user || {};

  return {
    form: {
      name: user.name || '',
      currentPassword: '',
      password: '',
      password2: '',
    },

    newEmail: '',
    emailPassword: '',
    emailSent: false,

    async changeEmail() {
      await api('profile.email', '/profile/email', 'POST', { email: this.newEmail, password: this.emailPassword });
      this.emailPassword = '';
      this.emailSent = true;
    },

    // TOTP enable flow.
    showTotpSetup: false,
    totpQR: null,
    totpSecret: null,
    totpCode: '',
    totpPassword: '',

    // TOTP disable flow.
    showDisableTotp: false,
    disablePassword: '',

    async onSubmit() {
      const data = await api('profile.save', '/profile', 'PUT', { name: this.form.name });
      u.toast(i18n.ts('globals.messages.updated', { name: data.username }));
    },

    async onChangePassword(e) {
      if (this.form.password !== this.form.password2) {
        u.toast(i18n.t('users.passwordMismatch'), 'danger');
        return;
      }

      const data = await api('profile.password', '/profile', 'PUT', {
        name: this.form.name,
        current_password: this.form.currentPassword,
        password: this.form.password,
      });
      this.form.currentPassword = '';
      this.form.password = '';
      this.form.password2 = '';

      // Reset the form to clear the browser's :user-invalid state on the emptied required fields.
      e.target.reset();
      u.toast(i18n.ts('globals.messages.updated', { name: data.username }));
    },

    // ===============
    // TOTP on/off flow.
    async onEnableTotp() {
      this.showTotpSetup = true;
      try {
        const data = await api('profile.totp', `/users/${user.id}/twofa/totp`, 'GET');
        this.totpQR = data.qr;
        this.totpSecret = data.secret;
        this.$nextTick(() => this.$refs.totpCode && this.$refs.totpCode.focus());
      } catch (e) {
        this.cancelTotp();
      }
    },

    async confirmTotp() {
      if (!this.totpCode || this.totpCode.length !== 6) {
        u.toast(i18n.t('globals.messages.invalidValue'), 'danger');
        return;
      }

      await api('profile.totp', `/users/${user.id}/twofa`, 'PUT', {
        secret: this.totpSecret,
        code: this.totpCode,
        password: this.totpPassword,
      });
      u.reload({ message: i18n.t('users.twoFAEnabled') });
    },

    cancelTotp() {
      this.showTotpSetup = false;
      this.totpQR = null;
      this.totpSecret = null;
      this.totpCode = '';
      this.totpPassword = '';
    },

    async confirmDisableTotp() {
      if (!this.disablePassword) {
        u.toast(i18n.ts('globals.messages.invalidFields', { name: i18n.t('globals.fields.password') }), 'danger');
        return;
      }

      await api('profile.totp', `/users/${user.id}/twofa`, 'DELETE', { password: this.disablePassword });
      u.reload({ message: i18n.t('globals.messages.done') });
    },

    cancelDisableTotp() {
      this.showDisableTotp = false;
      this.disablePassword = '';
    },
  };
}

document.addEventListener('alpine:init', () => {
  Alpine.data('profileView', profileView);
}, { once: true });
