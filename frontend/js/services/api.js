import { config } from '../config.js';

const API_URL = config.apiUrl.replace(/\/+$/, '');

async function readResponse(response, fallback) {
    if (!response.ok) {
        const body = await response.json().catch(() => null);
        throw new Error(body?.error || `${fallback} (HTTP ${response.status})`);
    }
    return response.json();
}

async function request(path, options, fallback) {
    return readResponse(await fetch(API_URL + path, options), fallback);
}

async function authenticatedRequest(user, path, options, fallback) {
    if (!user) throw new Error('Your session has ended. Sign in again.');
    const send = async forceRefresh => {
        const token = await user.getIdToken(forceRefresh);
        return fetch(API_URL + path, {
            ...options,
            headers: { ...options.headers, Authorization: `Bearer ${token}` }
        });
    };
    let response = await send(false);
    if (response.status === 401) {
        response = await send(true);
        if (response.status === 401) throw new Error('Your session has expired. Sign out and sign in again.');
    }
    return readResponse(response, fallback);
}

export function fetchArtworks() {
    return request('/artworks', {}, 'Failed to fetch artworks');
}

export function createArtwork(formData, user) {
    return authenticatedRequest(user, '/artworks', { method: 'POST', body: formData }, 'Failed to create artwork');
}

export function updateArtwork(id, data, user) {
    return authenticatedRequest(user, `/artworks/${id}`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(data)
    }, 'Failed to update artwork');
}

export function deleteArtwork(id, user) {
    return authenticatedRequest(user, `/artworks/${id}`, { method: 'DELETE' }, 'Failed to delete artwork');
}

export function fetchResumeURL() {
    return request('/resume', {}, 'Failed to fetch resume URL');
}

export function uploadResume(formData, user) {
    return authenticatedRequest(user, '/resume', { method: 'POST', body: formData }, 'Failed to upload resume');
}
