import { config } from '../config.js';

const API_URL = config.apiUrl.replace(/\/+$/, '');

async function request(path, options, fallback) {
    const response = await fetch(API_URL + path, options);
    if (!response.ok) {
        const body = await response.json().catch(() => null);
        throw new Error(body?.error || `${fallback} (HTTP ${response.status})`);
    }
    return response.json();
}

function authorization(token) {
    return { Authorization: `Bearer ${token}` };
}

export function fetchArtworks() {
    return request('/artworks', {}, 'Failed to fetch artworks');
}

export function createArtwork(formData, token) {
    return request('/artworks', { method: 'POST', headers: authorization(token), body: formData }, 'Failed to create artwork');
}

export function updateArtwork(id, data, token) {
    return request(`/artworks/${id}`, {
        method: 'PUT',
        headers: { ...authorization(token), 'Content-Type': 'application/json' },
        body: JSON.stringify(data)
    }, 'Failed to update artwork');
}

export function deleteArtwork(id, token) {
    return request(`/artworks/${id}`, { method: 'DELETE', headers: authorization(token) }, 'Failed to delete artwork');
}

export function fetchResumeURL() {
    return request('/resume', {}, 'Failed to fetch resume URL');
}

export function uploadResume(formData, token) {
    return request('/resume', { method: 'POST', headers: authorization(token), body: formData }, 'Failed to upload resume');
}
