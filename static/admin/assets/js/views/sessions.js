import Alpine from 'alpinejs';
import {
  api,
  i18n,
} from '../main.js';
import * as u from '../utils.js';

// sessionsView is the login sessions table. url is the API path of the sessions.
function sessionsView(url) {
  return {
    async onClearSession(id) {
      if (!(await u.confirm())) {
        return;
      }

      await api('sessions', `${url}/${id}`, 'DELETE');
      u.reload({ message: i18n.t('globals.messages.done') });
    },
  };
}

document.addEventListener('alpine:init', () => {
  Alpine.data('sessionsView', sessionsView);
}, { once: true });
