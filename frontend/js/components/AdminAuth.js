import { verifyAdminSession } from '../services/adminSession.js';
import { syncScrollLock } from './modalScroll.js';
import { config } from '../config.js';
import { initializeApp } from "https://www.gstatic.com/firebasejs/10.9.0/firebase-app.js";
import { getAuth, setPersistence, browserLocalPersistence, onAuthStateChanged, signInWithEmailAndPassword, signOut } from "https://www.gstatic.com/firebasejs/10.9.0/firebase-auth.js";

const app = initializeApp(config.firebase);
export const auth = getAuth(app);
const persistenceReady = setPersistence(auth, browserLocalPersistence).catch(error => {
    console.warn('Local session storage is unavailable', error);
});

export class Admin {
    constructor(modalElement) {
        this.modal = modalElement;
        this.adminUser = null;
        this.interactiveLogin = false;
        this.pendingVerification = null;
        this.toggling = false;
        
        if (!this.modal) return;
        
        this.closeBtn = this.modal.querySelector('#login-close');
        this.form = this.modal.querySelector('#login-form');
        this.overlay = this.modal.querySelector('#login-overlay');

        this.sessionReady = this.initAuthListener();

        if (this.form) {
            this.initEventListeners();
        }
    }

    async initAuthListener() {
        await persistenceReady;
        return new Promise(resolve => {
            let settled = false;
            const finishInitial = () => {
                if (!settled) {
                    settled = true;
                    resolve();
                }
            };

            onAuthStateChanged(auth, async user => {
                this.adminUser = null;
                if (!user) {
                    this.interactiveLogin = false;
                    await this.setEditing(false);
                    finishInitial();
                    return;
                }

                // Always start page loads in visitor view; only auto-enable editing
                // right after an explicit interactive sign-in from the login modal.
                const activateAfterVerify = this.interactiveLogin;
                this.interactiveLogin = false;

                const check = verifyAdminSession(auth, user, { silent: !activateAfterVerify });
                this.pendingVerification = check;
                const authorized = await check;
                if (this.pendingVerification === check) {
                    this.pendingVerification = null;
                }

                if (!authorized || auth.currentUser !== user) {
                    await this.setEditing(false);
                    finishInitial();
                    return;
                }

                this.adminUser = user;
                if (activateAfterVerify) {
                    await this.setEditing(true);
                }
                finishInitial();
            });
        });
    }

    async setEditing(editing) {
        document.body.classList.toggle('admin-mode', editing);
        if (!editing) {
            document.dispatchEvent(new CustomEvent('adminModeDeactivated'));
            return;
        }
        this.assetsReady ??= this.loadAdminAssets();
        await this.assetsReady;
        if (this.adminUser && this.adminUser === auth.currentUser && document.body.classList.contains('admin-mode')) {
            document.dispatchEvent(new CustomEvent('adminModeActivated', { detail: { user: auth.currentUser } }));
        }
    }

    initEventListeners() {
        document.addEventListener('keydown', (e) => {
            if (e.ctrlKey && e.shiftKey && e.key.toLowerCase() === config.adminShortcut.toLowerCase()) {
                e.preventDefault();
                this.toggleModal();
            }
        });

        document.getElementById('admin-logout').addEventListener('click', () => this.logout());

        if (this.closeBtn) {
            this.closeBtn.addEventListener('click', () => this.closeModal());
        }
        if (this.overlay) {
            this.overlay.addEventListener('click', () => this.closeModal());
        }

        this.form.addEventListener('submit', (e) => {
            e.preventDefault();
            this.authenticate();
        });
    }

    async toggleModal() {
        if (this.toggling) return;
        this.toggling = true;
        try {
            await this.sessionReady;
            if (this.pendingVerification) {
                await this.pendingVerification;
            }

            if (this.adminUser && this.adminUser === auth.currentUser) {
                this.closeModal();
                await this.setEditing(!document.body.classList.contains('admin-mode'));
                return;
            }

            if (auth.currentUser) {
                const current = auth.currentUser;
                const authorized = await verifyAdminSession(auth, current, { silent: false });
                if (authorized && auth.currentUser === current) {
                    this.adminUser = current;
                    this.closeModal();
                    await this.setEditing(true);
                }
                return;
            }

            if (this.modal.classList.contains('hidden')) {
                this.modal.classList.remove('hidden');
                document.body.classList.add('modal-open');
                setTimeout(() => {
                    const emailInput = this.modal.querySelector('#admin-email');
                    if (emailInput) emailInput.focus();
                }, 100);
            } else {
                this.closeModal();
            }
        } finally {
            this.toggling = false;
        }
    }

    async logout() {
        try {
            await signOut(auth);
        } catch (error) {
            console.error("Logout error:", error);
        }
    }

    closeModal() {
        this.modal.classList.add('hidden');
        syncScrollLock();
    }

    async authenticate() {
        const emailInput = this.modal.querySelector('#admin-email');
        const passInput = this.modal.querySelector('#admin-pass');
        
        const email = emailInput ? emailInput.value : '';
        const password = passInput ? passInput.value : '';

        if (email.length > 0 && password.length > 0) {
            const submit = this.form.querySelector('button[type="submit"]');
            if (submit.disabled) return;
            submit.disabled = true;
            this.interactiveLogin = true;
            try {
                await persistenceReady;
                await signInWithEmailAndPassword(auth, email, password);
                this.closeModal();
                if (emailInput) emailInput.value = '';
                if (passInput) passInput.value = '';
            } catch (error) {
                this.interactiveLogin = false;
                console.error("Authentication failed:", error);
                alert("Login failed: " + error.message);
            } finally {
                submit.disabled = false;
            }
        }
    }

    loadAdminAssets() {
        const assets = [
            { type: 'css', url: 'https://cdn.jsdelivr.net/npm/slim-select@2.9.2/dist/slimselect.css' },
            { type: 'js', url: 'https://cdn.jsdelivr.net/npm/slim-select@2.9.2/dist/slimselect.min.js' },
            { type: 'css', url: 'https://cdn.jsdelivr.net/npm/flatpickr@4.6.13/dist/flatpickr.min.css' },
            { type: 'js', url: 'https://cdn.jsdelivr.net/npm/flatpickr@4.6.13/dist/flatpickr.min.js' }
        ];

        const loadPromises = assets.map(asset => {
            return new Promise((resolve, reject) => {
                if (asset.type === 'css') {
                    if (document.querySelector(`link[href="${asset.url}"]`)) return resolve();
                    const link = document.createElement('link');
                    link.rel = 'stylesheet';
                    link.href = asset.url;
                    link.onload = resolve;
                    link.onerror = reject;
                    const customStyles = document.querySelector('link[href="./assets/css/gallery.css"]');
                    if (customStyles) {
                        document.head.insertBefore(link, customStyles);
                    } else {
                        document.head.appendChild(link);
                    }
                } else if (asset.type === 'js') {
                    if (document.querySelector(`script[src="${asset.url}"]`)) return resolve();
                    const script = document.createElement('script');
                    script.src = asset.url;
                    script.onload = resolve;
                    script.onerror = reject;
                    document.head.appendChild(script);
                }
            });
        });

        return Promise.allSettled(loadPromises);
    }
}
