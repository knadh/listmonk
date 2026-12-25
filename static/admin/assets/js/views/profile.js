import Alpine from 'alpinejs';
import {
  api,
  i18n,
} from '../main.js';
import * as u from '../utils.js';

// profileView is the logged in user's own profile page.
function profileView(hasPasskeys) {
  const user = window._user || {};
  const canVerifyPasskey = hasPasskeys && !!window.PublicKeyCredential?.parseRequestOptionsFromJSON;
  const defaultAuth = canVerifyPasskey ? 'passkey' : 'password';

  // Keep the passkey dialog and the inline TOTP forms independent.
  const identityForm = () => ({ authMethod: defaultAuth, authPassword: '' });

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

    ...identityForm(),
    identityForm,
    canVerifyPasskey,
    verifying: false,

    async verifyIdentity(action) {
      if (this.verifying) return;
      this.verifying = true;
      const password = this.authPassword;
      this.authPassword = '';

      try {
        const auth = {};
        if (this.authMethod === 'password') {
          auth.password = password;
        } else {
          const opts = await api('profile.passkey', '/profile/passkeys/verify', 'POST');
          const publicKey = PublicKeyCredential.parseRequestOptionsFromJSON(opts);
          auth.passkey = await navigator.credentials.get({ publicKey });
        }
        await action.call(this, auth);
      } catch (e) {
        // api() already displays server errors.
        if ((e instanceof DOMException || e instanceof TypeError) && e.name !== 'NotAllowedError') {
          u.toast(i18n.t(e.name === 'InvalidStateError' ? 'users.passkeyExists' : 'users.passkeyError'), 'danger');
        }
      } finally {
        this.verifying = false;
      }
    },

    passkeySupported: !!window.PublicKeyCredential?.parseCreationOptionsFromJSON,
    passkeyID: 0,
    passkeyName: '',

    openPasskey(id = 0, name = '') {
      this.passkeyID = id;
      this.passkeyName = name;
      this.authMethod = defaultAuth;
      this.$nextTick(() => this.$refs.passkeyDialog.showModal());
    },

    async savePasskey(auth) {
      if (this.passkeyID) {
        await api('profile.passkey', `/profile/passkeys/${this.passkeyID}`, 'DELETE', auth);
      } else {
        const data = await api('profile.passkey', '/profile/passkeys/begin', 'POST', { name: this.passkeyName, ...auth });
        const publicKey = PublicKeyCredential.parseCreationOptionsFromJSON(data);
        const key = await navigator.credentials.create({ publicKey });
        await api('profile.passkey', '/profile/passkeys', 'POST', key);
      }
      u.reload({ message: i18n.ts(this.passkeyID ? 'globals.messages.deleted' : 'globals.messages.created', { name: this.passkeyName }) });
    },

    // TOTP setup and removal.
    showTotpSetup: false,
    totpQR: null,
    totpSecret: null,
    totpCode: '',
    showDisableTotp: false,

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
      } catch (e) {
        this.cancelTotp();
      }
    },

    async confirmTotp(auth) {
      await api('profile.totp', `/users/${user.id}/twofa`, 'PUT', { code: this.totpCode, ...auth });
      u.reload({ message: i18n.t('users.totpEnabled') });
    },

    cancelTotp() {
      this.showTotpSetup = false;
      this.totpQR = null;
      this.totpSecret = null;
      this.totpCode = '';
    },

    async confirmDisableTotp(auth) {
      await api('profile.totp', `/users/${user.id}/twofa`, 'DELETE', auth);
      u.reload({ message: i18n.t('globals.messages.done') });
    },
  };
}

document.addEventListener('alpine:init', () => {
  Alpine.data('profileView', profileView);
}, { once: true });
