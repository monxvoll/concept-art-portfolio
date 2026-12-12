import { syncScrollLock } from './components/modalScroll.js';
import { attachProjectSuggest, setProjectSuggestions } from './components/projectSuggest.js';
// Entry point - initializes all components and handles page-level routing
import { fetchArtworks, deleteArtwork, createArtwork, updateArtwork, fetchResumeURL, uploadResume } from './services/api.js';
import { Collage } from './components/Collage.js';
import { Modal } from './components/Modal.js';
import { Admin, auth } from './components/AdminAuth.js';
import { AddArtwork } from './components/AddArtwork.js';
import { config } from './config.js';

let artworks = [];

document.addEventListener('DOMContentLoaded', async () => {

    // Inject config values (name, role, email, etc.) into the DOM
    const initConfig = () => {
        const setEl = (id, text) => {
            const el = document.getElementById(id);
            if (el) el.textContent = text;
        };
        const setAttr = (id, attr, val) => {
            const el = document.getElementById(id);
            if (el) el.setAttribute(attr, val);
        };

        setEl('config-name', config.name);
        setEl('config-role', config.role);
        setEl('config-resume-name', config.name);
        setEl('config-resume-role', config.role);
        setEl('config-login-subtitle', config.name);
        setEl('config-copyright', `© ${config.year} ${config.name}. All rights reserved.`);

        setAttr('config-contact', 'href', `mailto:${config.email}`);
        setAttr('config-footer-contact', 'href', `mailto:${config.email}`);
        setEl('config-footer-contact', `Drop me a line at ${config.email}`);
        document.title = `${config.role} Portfolio - ${config.name}`;

        // Populate category <select> dropdowns from config
        const categories = config.categories || [];
        const popSelect = (id) => {
            const sel = document.getElementById(id);
            if (!sel) return;
            const firstOpt = sel.options[0];
            sel.innerHTML = '';
            sel.appendChild(firstOpt);
            categories.forEach(cat => {
                const opt = document.createElement('option');
                opt.value = cat;
                opt.textContent = cat;
                sel.appendChild(opt);
            });
        };
        popSelect('add-artwork-category');
        popSelect('modal-category-select');
    };
    initConfig();

    let galleryLoadFailed = false;
    try {
        artworks = await fetchArtworks();
    } catch (e) {
        console.error("Failed to fetch artworks:", e);
        galleryLoadFailed = true;
        artworks = [];
    }

    // Prevent browser from restoring scroll position on reload
    if ('scrollRestoration' in history) {
        history.scrollRestoration = 'manual';
    }

    const parseDateValue = value => {
        if (!value) return -Infinity;
        const time = Date.parse(value);
        return Number.isNaN(time) ? -Infinity : time;
    };

    const byDateDesc = (a, b) => {
        const dateA = parseDateValue(a.artwork_date);
        const dateB = parseDateValue(b.artwork_date);
        if (dateA !== dateB) return dateB > dateA ? 1 : -1;

        const createdA = parseDateValue(a.createdAt);
        const createdB = parseDateValue(b.createdAt);
        if (createdA !== createdB) return createdB > createdA ? 1 : -1;

        return (a.id || '').localeCompare(b.id || '');
    };

    // Read the artwork slug from the URL query string (?artwork=slug)
    const getUrlSlug = () => new URLSearchParams(window.location.search).get('artwork');

    // Core DOM references
    const collageContainer = document.getElementById('collage-container');
    const artworkModalEl = document.getElementById('artwork-modal');
    const loginModalEl = document.getElementById('login-modal');
    const addArtworkModalEl = document.getElementById('add-artwork-modal');

    // Initialize components
    const modal = new Modal(artworkModalEl, artworks, async (id, data) => {
        try {

            const updated = await updateArtwork(id, data, auth.currentUser);
            const art = artworks.find(a => a.id === id);
            if (art) {
                Object.assign(art, updated);
            }
            artworks.sort(byDateDesc);
            renderGallery();
        } catch (e) {
            console.error("Failed to update artwork", e);
            alert(e.message);
            throw e;
        }
    });
    
    const addArtworkModal = new AddArtwork(addArtworkModalEl, async (formData) => {
        try {

            const newArtwork = await createArtwork(formData, auth.currentUser);
            artworks.push(newArtwork);
            artworks.sort(byDateDesc);
            renderGallery();
        } catch (e) {
            console.error("Failed to add artwork", e);
            alert(e.message);
            throw e;
        }
    });

    const admin = new Admin(loginModalEl);

    // Sort artworks newest-first before initial render
    artworks.sort(byDateDesc);

    const collage = new Collage(collageContainer, artworks, (artwork) => {
        modal.open(artwork);
    }, galleryLoadFailed);

    attachProjectSuggest(document.getElementById('add-artwork-project'));
    attachProjectSuggest(document.getElementById('modal-project-input'));

    function renderGallery() {
        const projects = new Map();
        artworks.forEach(art => {
            const name = art.project?.trim();
            if (name && !projects.has(name.toLowerCase())) projects.set(name.toLowerCase(), name);
        });
        const suggestions = Array.from(projects.values()).sort((a, b) => a.localeCompare(b));
        setProjectSuggestions(suggestions);
        collage.render();
    }
    renderGallery();

    // -- Resume Modal --

    const resumeBtn = document.getElementById('nav-resume');
    const resumeModal = document.getElementById('resume-modal');
    const resumeClose = document.getElementById('resume-close');
    const resumeOverlay = document.getElementById('resume-overlay');
    const resumeContent = document.getElementById('resume-content');
    const resumeDownloadBtn = document.getElementById('resume-download-btn');
    const resumeUploadFile = document.getElementById('resume-upload-file');
    const resumeUploadBtn = document.getElementById('resume-upload-btn');

    const showResumeLink = url => {
        if (url) {
            resumeDownloadBtn.href = url;
            resumeDownloadBtn.hidden = false;
        }
    };

    // Load initial resume URL
    fetchResumeURL().then(data => {
        showResumeLink(data.url);
    }).catch(e => console.error("Failed to load resume URL", e));

    if (resumeUploadBtn && resumeUploadFile) {
        resumeUploadBtn.addEventListener('click', () => {
            resumeUploadFile.click();
        });

        resumeUploadFile.addEventListener('change', async (e) => {
            const file = e.target.files[0];
            if (!file) return;

            try {

                
                resumeUploadBtn.textContent = 'Uploading...';
                resumeUploadBtn.disabled = true;

                const formData = new FormData();
                formData.append('resume', file);
                
                const data = await uploadResume(formData, auth.currentUser);
                if (data.url) {
                    showResumeLink(data.url);
                    alert("Resume updated!");
                }
            } catch (err) {
                console.error("Resume upload failed", err);
                alert(err.message);
            } finally {
                resumeUploadBtn.textContent = 'Upload New PDF';
                resumeUploadBtn.disabled = false;
                resumeUploadFile.value = '';
            }
        });
    }

    const openResume = (pushHistory = true) => {
        resumeContent.scrollTop = 0;
        resumeModal.classList.remove('hidden');
        document.body.classList.add('modal-open');
        if (pushHistory) {
            window.history.pushState({ resume: true }, '', window.location.pathname + '#resume');
        }
    };

    const closeResume = (pushHistory = true) => {
        resumeModal.classList.add('hidden');
        syncScrollLock();
        if (pushHistory) {
            window.history.pushState(null, '', window.location.pathname);
        }
    };

    resumeBtn.addEventListener('click', () => openResume(true));
    resumeClose.addEventListener('click', () => closeResume(true));
    resumeOverlay.addEventListener('click', () => closeResume(true));


    // -- URL Routing --
    // Syncs modal state (artwork / resume) with the browser URL on load and popstate

    const handleRoute = () => {
        const slug = getUrlSlug();
        const isResume = window.location.hash === '#resume';

        if (isResume) {
            openResume(false);
        } else if (!resumeModal.classList.contains('hidden')) {
            closeResume(false);
        }

        if (slug && !isResume) {
            const targetArt = artworks.find(a => a.slug === slug);
            if (targetArt) {
                modal.open(targetArt, false);
            } else {
                modal.close(false);
            }
        } else {
            modal.close(false);
        }
    };

    handleRoute();
    window.addEventListener('popstate', handleRoute);

    // -- Back-to-top button --

    const backToTopBtn = document.getElementById('back-to-top');

    window.addEventListener('scroll', () => {
        if (window.scrollY > 300) {
            backToTopBtn.classList.add('visible');
        } else {
            backToTopBtn.classList.remove('visible');
        }
    }, { passive: true });

    backToTopBtn.addEventListener('click', (e) => {
        e.preventDefault();
        window.scrollTo({
            top: 0,
            behavior: 'smooth'
        });
    });

    backToTopBtn.addEventListener('touchstart', (e) => {
        e.preventDefault();
        window.scrollTo({
            top: 0,
            behavior: 'smooth'
        });
    }, { passive: false });

    // -- Delete artwork confirmation (mock to API) --

    const confirmModal = document.getElementById('confirm-modal');
    const confirmOverlay = document.getElementById('confirm-overlay');
    const confirmCancel = document.getElementById('confirm-cancel');
    const confirmDelete = document.getElementById('confirm-delete');
    const confirmArtTitle = document.getElementById('confirm-art-title');
    let artworkToDelete = null;

    document.addEventListener('requestDeleteArtwork', (e) => {
        if (!document.body.classList.contains('admin-mode') || confirmDelete.disabled) return;
        artworkToDelete = e.detail;
        document.body.classList.add('modal-open');
        confirmArtTitle.textContent = artworkToDelete.title;
        confirmModal.classList.remove('hidden');
    });

    const closeConfirmModal = () => {
        if (confirmDelete.disabled && document.body.classList.contains('admin-mode')) return;
        confirmModal.classList.add('hidden');
        syncScrollLock();
        artworkToDelete = null;
        if (document.activeElement) document.activeElement.blur();
    };


    document.addEventListener('adminModeDeactivated', closeConfirmModal);

    // Fullscreen has a higher z-index. The dialogs share a z-index and
    // paint in DOM order, so the last visible dialog is on top.
    const closeDialog = {
        'artwork-modal': () => modal.close(),
        'resume-modal': () => closeResume(true),
        'login-modal': () => admin.closeModal(),
        'confirm-modal': closeConfirmModal,
        'add-artwork-modal': () => addArtworkModal.close()
    };
    document.addEventListener('keydown', e => {
        if (e.key !== 'Escape' || e.defaultPrevented) return;
        if (!modal.fullscreenView.classList.contains('hidden')) {
            modal.closeFullscreen();
            return;
        }
        const dialogs = document.querySelectorAll('.modal:not(.hidden)');
        if (dialogs.length) closeDialog[dialogs[dialogs.length - 1].id]();
    });

    if (confirmOverlay) confirmOverlay.addEventListener('click', closeConfirmModal);
    if (confirmCancel) confirmCancel.addEventListener('click', closeConfirmModal);

    if (confirmDelete) confirmDelete.addEventListener('click', async () => {
        if (document.body.classList.contains('admin-mode') && artworkToDelete && !confirmDelete.disabled) {
            const id = artworkToDelete.id;
            confirmDelete.disabled = true;
            try {

                await deleteArtwork(id, auth.currentUser);
                
                const index = artworks.findIndex(a => a.id === id);
                if (index > -1) {
                    artworks.splice(index, 1);
                    renderGallery();
                }
            } catch (e) {
                console.error("Failed to delete artwork", e);
                alert(e.message);
            }
            confirmDelete.disabled = false;
            closeConfirmModal();
        }
    });

    // -- Add Artwork button (admin only, visibility handled via CSS) --

    const addArtworkBtn = document.getElementById('add-artwork-btn');
    if (addArtworkBtn) {
        addArtworkBtn.addEventListener('click', () => {
            addArtworkModal.open();
        });
    }
});
