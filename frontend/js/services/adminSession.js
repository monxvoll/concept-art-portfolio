import { onAuthStateChanged, signOut } from "https://www.gstatic.com/firebasejs/10.9.0/firebase-auth.js";
import { config } from '../config.js';

// Authentication establishes identity. The API decides which identity can edit.
export function onAdminSessionChanged(auth, listener) {
    return onAuthStateChanged(auth, async user => {
        listener(null);
        if (!user) return;

        const verify = async refresh => fetch(config.apiUrl.replace(/\/+$/, '') + '/admin/session', {
            headers: { Authorization: `Bearer ${await user.getIdToken(refresh)}` },
            cache: 'no-store'
        });
        try {
            let response = await verify(false);
            if (response.status === 401 && auth.currentUser === user) response = await verify(true);
            if (auth.currentUser !== user) return;
            if (response.status === 401 || response.status === 403) {
                await signOut(auth);
                alert('This account does not have administrator access.');
                return;
            }
            if (response.status !== 204) throw new Error('Unexpected session response');
            listener(user);
        } catch (error) {
            if (auth.currentUser !== user) return;
            console.error('Administrator access check failed', error);
            alert('Could not verify administrator access. Please try again.');
        }
    });
}
