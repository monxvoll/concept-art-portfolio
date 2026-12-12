// Used by standalone static hosts (local servers and Cloudflare Pages).
// The Go server replaces this module with its same-origin default ('/api').
const loopback = ['localhost', '127.0.0.1', '[::1]'];

// Production API on Render. Update it if the Render service URL changes.
const productionApiUrl = 'https://concept-art-portfolio-api.onrender.com/api';

export const defaultApiUrl = loopback.includes(globalThis.location?.hostname)
    ? `http://${location.hostname}:8080/api`
    : productionApiUrl;
