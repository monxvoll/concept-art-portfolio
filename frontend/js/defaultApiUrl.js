// Used by standalone static servers. The Go server supplies its same-origin default.
const loopback = ['localhost', '127.0.0.1', '[::1]'];
export const defaultApiUrl = loopback.includes(globalThis.location?.hostname)
    ? `http://${location.hostname}:8080/api`
    : '/api';
