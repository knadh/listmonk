// Runtime configuration provided by the SSR admin layout.
export const config = (typeof window !== 'undefined' && window._LM_CONFIG) || {};

export const urls = {
  api: `${config.root_path || ''}/api`,
  admin: `${config.root_path || ''}/admin`,
};
