import { onAuthStateChanged, signOut } from "https://www.gstatic.com/firebasejs/10.9.0/firebase-auth.js";
import { config } from '../config.js';

// Authentication establishes identity. The API decides which identity can edit.
export async function verifyAdminSession(auth, user = auth.currentUser, { silent = false } = {}) {
    if (!user) return false;

    const verify = async refresh => fetch(config.apiUrl.replace(/\/+$/, '') + '/admin/session', {
        headers: { Authorization: `Bearer ${await user.getIdToken(refresh)}` },
        cache: 'no-store'
    });
    try {
        let response = await verify(false);
        if (response.status === 401 && auth.currentUser === user) response = await verify(true);
        if (auth.currentUser !== user) return false;
        if (response.status === 401 || response.status === 403) {
            await signOut(auth);
            if (!silent) alert('This account does not have administrator access.');
            return false;
        }
        if (response.status !== 204) throw new Error('Unexpected session response');
        return true;
    } catch (error) {
        if (auth.currentUser !== user) return false;
        console.error('Administrator access check failed', error);
        if (!silent) alert('Could not verify administrator access. Please try again.');
        return false;
    }
}

export function onAdminSessionChanged(auth, listener) {
    return onAuthStateChanged(auth, async user => {
        listener(null);
        if (!user) return;

        if (await verifyAdminSession(auth, user) && auth.currentUser === user) {
            listener(user);
        }
    });
}
