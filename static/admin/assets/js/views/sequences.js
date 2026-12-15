import Alpine from 'alpinejs';
import { api, i18n } from '../main.js';
import * as u from '../utils.js';

const endpoint = '/sequences';
const step = (delay = 0) => ({
  campaign_id: 0, delay_minutes: delay, window_start: '', window_end: '',
});

function sequencesView() {
  return {
    items: [], campaigns: [], enrollments: [], selected: null, form: null,
    recipient: '', filter: '', ready: false, timer: null,
    zones: [...new Set(['UTC', Intl.DateTimeFormat().resolvedOptions().timeZone,
      ...(Intl.supportedValuesOf?.('timeZone') || [])])],

    async init() {
      await this.refresh();
      this.ready = true;
      this.timer = setInterval(() => {
        if (!document.hidden && !this.form && !this.isLoading('sequences')) this.refresh();
      }, 15000);
    },

    destroy() { clearInterval(this.timer); },

    async refresh(id) {
      const [items, campaigns] = await Promise.all([
        api('sequences', endpoint), api('sequenceCampaigns', endpoint + '/campaigns'),
      ]);
      this.items = items;
      this.campaigns = campaigns;
      this.selected = items.find((q) => q.id === (id ?? this.selected?.id)) || items[0] || null;
      await this.loadEnrollments();
    },

    async select(q) {
      this.selected = q;
      this.recipient = '';
      this.filter = '';
      this.enrollments = [];
      await this.loadEnrollments();
    },

    async loadEnrollments() {
      const id = this.selected?.id;
      if (!id) return;
      const rows = await api('enrollments', endpoint + '/' + id + '/enrollments?email=' + encodeURIComponent(this.filter.trim()));
      if (this.selected?.id === id) this.enrollments = rows;
    },

    campaign(id) { return this.campaigns.find((c) => c.id === id); },
    state(key) { return i18n.t('sequences.' + key); },
    date(value) { return new Date(value).toLocaleString(undefined, { timeZone: this.selected.timezone }); },

    edit(q) {
      this.form = q ? JSON.parse(JSON.stringify(q)) : {
        name: '', timezone: Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC', steps: [step()],
      };
      this.$nextTick(() => this.$refs.name.focus());
    },

    add() {
      this.form.steps.push(step(Number(this.form.steps.at(-1).delay_minutes) + 1440));
    },

    used(c, index) {
      return this.form.steps.some((other, i) => i !== index && this.campaign(other.campaign_id)?.list_id === c.list_id);
    },

    async save() {
      const { id, name, timezone, steps } = this.form;
      const saved = await api('sequenceSave', id ? endpoint + '/' + id : endpoint, id ? 'PUT' : 'POST',
        { name, timezone, steps: steps.map((st) => ({ ...st, list_id: this.campaign(st.campaign_id)?.list_id })) });
      this.form = null;
      this.filter = '';
      this.recipient = '';
      await this.refresh(saved.id);
    },

    async toggle() {
      await api('sequenceSave', endpoint + '/' + this.selected.id + '/status', 'PUT', { enabled: !this.selected.enabled });
      await this.refresh();
    },

    async remove() {
      if (!(await u.confirm(i18n.t('sequences.confirmDelete')))) return;
      await api('sequenceSave', endpoint + '/' + this.selected.id, 'DELETE');
      this.filter = '';
      this.recipient = '';
      await this.refresh();
    },

    async enroll() {
      const value = this.recipient.trim();
      const payload = /^\d+$/.test(value) ? { subscriber_id: Number(value) } : { email: value };
      const row = await api('enroll', endpoint + '/' + this.selected.id + '/enroll', 'POST', payload);
      u.toast('#' + row.subscriber_id + ' · ' + this.state(row.state));
      this.recipient = '';
      this.filter = '';
      await this.refresh();
    },

    async stop(subscriber) {
      if (!(await u.confirm())) return;
      await api('sequenceSave', endpoint + '/' + this.selected.id + '/enrollments/' + subscriber, 'DELETE');
      await this.refresh();
    },
  };
}

document.addEventListener('alpine:init', () => Alpine.data('sequencesView', sequencesView), { once: true });
