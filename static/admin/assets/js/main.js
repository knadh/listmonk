import '@knadh/oat';
import Alpine from 'alpinejs';
import { config, urls } from './config.js';
import { I18n } from './i18n.js';
import { register as registerTable } from './table.js';
import { tagAutocomplete, tagNode } from './tag-selector.js';
import * as u from './utils.js';

export { config, urls };

// ==============================
// Private constants.
const reParam = /\{([a-z0-9-.]+)\}/ig;
const storeName = 'admin';

// ========
// Private functions.
function setupAlpine() {
  // Register global store.
  if (!Alpine.store(storeName)) {
    Alpine.store(storeName, {
      loading: {},
    });
  }

  // Register reusable components.
  registerTable(i18n);

  // Register a global Alpine admin app bound to <body> for template helpers.
  Alpine.data('adminApp', () => ({
    isLoading,
    copyToClipboard: u.copyToClipboard,
    listAutocomplete,
    listTagNode,
    normalizeTags: u.normalizeTags,
    niceDate: u.niceDate,

    theme: localStorage.getItem('theme') || 'auto',

    setTheme(mode) {
      this.theme = mode;

      if (mode === 'auto') {
        localStorage.removeItem('theme');
        document.documentElement.style.colorScheme = '';
      } else {
        localStorage.setItem('theme', mode);
        document.documentElement.style.colorScheme = mode;
      }
    },

    // Clear (DELETE) everything at an API path, eg: sessions, audit log, and reload the page.
    async clearAll(uri, message) {
      if (!(await u.confirm(message))) {
        return;
      }

      await api('clear', uri, 'DELETE');
      u.reload({ message: i18n.t('globals.messages.done') });
    },

    // Trigger an app restart (from the "needs restart" notice), then poll the
    // health endpoint until the app is back up and reload the page.
    async restartApp() {
      if (!(await u.confirm(i18n.t('settings.confirmRestart')))) {
        return;
      }

      let resp;
      try {
        resp = await api('reload', '/admin/reload', 'POST');
      } catch {
        return;
      }

      u.toast(i18n.ts('globals.messages.updated', { name: i18n.t('globals.terms.settings') }));

      // root_url changed. Redirect to new URL.
      await waitForRestart(resp.redirect_url);
      if (resp.redirect_url) {
        u.redirect(resp.redirect_url);
        return;
      }

      window.location.reload();
    },

    async onLogout(logoutURL, loginURL) {
      const resp = await fetch(logoutURL, { method: 'POST' });
      const out = await resp.json();
      window.location.href = out.redirect_url || loginURL;
    },
  }));
}

// Subscribe to the server's error event stream and toast server-side errors as
// they happen. The stream is only advertised (data-error-events on <body>) to
// users who have permission to read it.
function listenErrorEvents() {
  if (!document.body.hasAttribute('data-error-events')) {
    return;
  }

  // Extract the message out of `file.go:123: message` log lines.
  const reMatchLog = /(.+?)\.go:\d+:(.+?)$/im;
  const maxEvents = 50;
  let src;
  let numEv = 0;

  function connect() {
    src = new EventSource(`${urls.api}/events?type=error`, { withCredentials: true });
    src.onmessage = onMessage;
  }

  function onMessage(e) {
    // Cap the number of toasts to not flood the UI on a burst of errors.
    if (numEv >= maxEvents) {
      src.close();
      return;
    }
    numEv += 1;

    let d = null;
    try {
      d = JSON.parse(e.data);
    } catch {
      return;
    }

    if (!d || d.type !== 'error' || !d.message) {
      return;
    }

    const msg = reMatchLog.exec(d.message.trim());
    u.toast(msg ? msg[2].trim() : d.message, 'error');
  }

  connect();

  // Pages in the back/forward cache can hold HTTP/1.1 connections open.
  window.addEventListener('pagehide', () => src.close());
  window.addEventListener('pageshow', (e) => {
    if (e.persisted && numEv < maxEvents) {
      connect();
    }
  });
}

// Return the global Alpine store.
function getStore() {
  return Alpine.store(storeName);
}


// ==============================
// Initialize i18n and attach it to utils.
export const i18n = new I18n((typeof window !== 'undefined' && window._LM_I18N) || {});
u.setI18n(i18n);


// ========
// Public functions.

// Poll a URL until it responds,
// If the root path changes, poll the new admin URL as the old health URL stops working.
export async function waitForRestart(url = `${urls.api}/health`) {
  const signal = AbortSignal.timeout(60000);
  while (!signal.aborted) {
    await new Promise((resolve) => setTimeout(resolve, 500));
    const resp = await fetch(url, { signal }).catch(() => null);
    if (resp?.ok) {
      return;
    }
  }
}

// ListTag is the object used in the <ot-taginput> list selector.
export class ListTag {
  constructor(list) {
    Object.assign(this, list);
  }

  toString() {
    return this.name;
  }
}

// List selector rendering and its locally available suggestions.
export function listTagNode(list, small = false) {
  return tagNode(list, 'list', small, list.id ? list.name : `${list.name} ${i18n.t('lists.deleted')}`);
}

export function listAutocomplete(el) {
  tagAutocomplete(el, {
    render: listTagNode,
    query: (q) => (window._lists || [])
      .filter((l) => l.name.toLowerCase().includes(q.toLowerCase()))
      .map((l) => new ListTag(l)),
  });
}

// Returns true if the given named api() call is currently loading.
export function isLoading(name) {
  return getStore().loading[name] === true;
}

// JSON API-request helper. Shows a toast on errors and also sets the loading{} states
// for the given request name which can be used for loading spinners on the UI.
export async function api(name, uri, method, data) {
  getStore().loading[name] = true;

  return fetch(`${urls.api}${uri}`, {
    method: method || 'GET',
    body: data ? JSON.stringify(data) : null,
    headers: {
      Accept: 'application/json',
      'Content-Type': 'application/json; charset=utf-8',
    },
  }).then(async (resp) => {
    getStore().loading[name] = false;

    const out = await resp.json().catch(() => ({}));
    if (resp.ok) {
      return out.data;
    }

    // Throw with the server message; the single .catch below shows the toast.
    throw new Error(out.message || resp.statusText);
  }).catch((err) => {
    getStore().loading[name] = false;
    u.toast(err.message, 'danger');
    throw err;
  });
}

// ========
(() => {
  // Show a toast if there's a reload-toast in sessionStorage.
  const toast = sessionStorage.getItem('reload-toast');
  if (toast) {
    try {
      u.toast(...Object.values(JSON.parse(toast)));
    } catch (err) { }
    sessionStorage.removeItem('reload-toast');
  }

  // Initialize Alpine after everything else is loaded.
  window.Alpine = Alpine;
  document.addEventListener('alpine:init', setupAlpine, { once: true });
  if (document.readyState === 'complete') {
    Alpine.start();
  } else {
    document.addEventListener('DOMContentLoaded', () => Alpine.start(), { once: true });
  }

  listenErrorEvents();
})();
