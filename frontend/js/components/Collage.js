// Masonry-style collage grid with lazy loading and entrance animations
export class Collage {
    /**
     * @param {HTMLElement} container - DOM element where the collage is rendered
     * @param {Array} artworks - Array of artwork objects
     * @param {Function} onArtworkClick - Callback when an artwork card is clicked
     */
    constructor(container, artworks, onArtworkClick, loadFailed = false) {
        this.container = container;
        this.artworks = artworks;
        this.loadFailed = loadFailed;
        this.onArtworkClick = onArtworkClick;
        this.currentColumns = 0;
        this.resizeTimer = null;

        // Re-render when the container width changes (handles window resize)
        this.resizeObserver = new ResizeObserver((entries) => {
            for (let entry of entries) {
                if (this.resizeTimer) clearTimeout(this.resizeTimer);
                this.resizeTimer = setTimeout(() => {
                    this.checkAndRender(entry.contentRect.width);
                }, 100);
            }
        });
        
        this.resizeObserver.observe(this.container);

        // Event delegation: handle clicks on artwork cards and delete buttons
        this.container.addEventListener('click', (e) => {
            const deleteBtn = e.target.closest('.collage__delete-btn');
            if (deleteBtn) {
                e.stopPropagation();
                const item = deleteBtn.closest('.collage__item');
                if (item) {
                    const artId = item.dataset.id;
                    const art = this.artworks.find(a => a.id === artId);
                    if (art) {
                        document.dispatchEvent(new CustomEvent('requestDeleteArtwork', { detail: art }));
                    }
                }
                return;
            }

            const item = e.target.closest('.collage__item');
            if (item) {
                const artId = item.dataset.id;
                const art = this.artworks.find(a => a.id === artId);
                if (art && this.onArtworkClick) {
                    this.onArtworkClick(art);
                }
            }
        });
    }

    // Public method that forces a full re-render
    render() {
        this.currentColumns = 0;
        this.checkAndRender();
    }

    // Only re-renders if the column count changed (avoids unnecessary DOM work)
    checkAndRender(width = this.container.clientWidth) {
        let cols = 3;
        if (width <= 768) {
            cols = 1;
        } else if (width <= 1200) {
            cols = 2;
        }

        if (this.currentColumns !== cols) {
            this.currentColumns = cols;
            this.forceRender();
        }
    }

    forceRender() {
        this.appearObserver?.disconnect();
        this.touchObserver?.disconnect();
        if (this.onScroll) window.removeEventListener('scroll', this.onScroll);
        cancelAnimationFrame(this.scrollFrame);
        this.container.innerHTML = '';

        if (this.loadFailed && this.artworks.length === 0) {
            const message = document.createElement('p');
            message.setAttribute('role', 'status');
            message.textContent = 'The gallery could not be loaded. Reload the page to try again.';
            this.container.appendChild(message);
            return;
        }
        this.loadFailed = false;

        const columns = [];
        for (let i = 0; i < this.currentColumns; i++) {
            const col = document.createElement('div');
            col.className = 'collage__column';
            columns.push(col);
            this.container.appendChild(col);
        }

        // Staggered entrance animation: each card delays slightly after the previous
        let appearDelay = 0;
        let appearTimeout = null;
        const appearObserver = this.appearObserver = new IntersectionObserver((entries) => {
            entries.forEach(entry => {
                if (entry.isIntersecting) {
                    setTimeout(() => {
                        entry.target.classList.add('is-visible');
                    }, appearDelay);
                    appearDelay += 100;

                    // Reset delay after a pause so new batches start fresh
                    clearTimeout(appearTimeout);
                    appearTimeout = setTimeout(() => {
                        appearDelay = 0;
                    }, 200);

                    appearObserver.unobserve(entry.target);
                }
            });
        }, { rootMargin: '50px 0px', threshold: 0.05 });

        // On touch devices (no hover), simulate hover by activating the card
        // closest to the vertical center of the viewport
        const hasHover = window.matchMedia('(hover: hover)').matches;
        let observer = null;

        if (!hasHover) {
            const observerOptions = {
                root: null,
                // Narrow 1px band at the center of the viewport
                rootMargin: '-49.5% 0px -49.5% 0px',
                threshold: 0
            };

            observer = this.touchObserver = new IntersectionObserver((entries) => {
                entries.forEach(entry => {
                    if (entry.isIntersecting) {
                        entry.target.classList.add('is-active');
                    } else {
                        entry.target.classList.remove('is-active');
                    }
                });
            }, observerOptions);

            // Edge case: when the user scrolls to the very bottom, the center-band
            // observer can't reach the last item. Detect this and force-activate it.
            let wasAtBottom = false;
            let scrollTicking = false;

            this.onScroll = () => {
                if (!scrollTicking) {
                    this.scrollFrame = window.requestAnimationFrame(() => {
                        const isAtBottom = (window.innerHeight + window.scrollY) >= document.documentElement.scrollHeight - 150;

                        if (isAtBottom) {
                            if (!wasAtBottom) {
                                const items = document.querySelectorAll('.collage__item');
                                if (items.length > 0) {
                                    const lastItem = items[items.length - 1];
                                    items.forEach(item => {
                                        if (item !== lastItem) item.classList.remove('is-active');
                                    });
                                    lastItem.classList.add('is-active');
                                }
                                wasAtBottom = true;
                            }
                        } else {
                            if (wasAtBottom) {
                                // Leaving the bottom: let the center-band observer take over again
                                const items = document.querySelectorAll('.collage__item');
                                if (items.length > 0) {
                                    const lastItem = items[items.length - 1];
                                    lastItem.classList.remove('is-active');
                                    const center = window.innerHeight / 2;
                                    items.forEach(item => {
                                        const r = item.getBoundingClientRect();
                                        if (r.top <= center && r.bottom >= center) {
                                            item.classList.add('is-active');
                                        }
                                    });
                                }
                                wasAtBottom = false;
                            }
                        }
                        scrollTicking = false;
                    });
                    scrollTicking = true;
                }
            };
            window.addEventListener('scroll', this.onScroll, { passive: true });
        }

        const heights = columns.map(() => 0);
        this.artworks.forEach((art, index) => {
            const item = document.createElement('div');
            item.className = 'collage__item';
            item.dataset.id = art.id;

            const img = document.createElement('img');
            const knownSize = art.width > 0 && art.height > 0;
            img.width = knownSize ? art.width : 1;
            img.height = knownSize ? art.height : 1;
            img.loading = index < columns.length ? 'eager' : 'lazy';
            if (index < columns.length) img.fetchPriority = 'high';

            // Only transform standard Cloudinary delivery URLs.
            if (/^https:\/\/res\.cloudinary\.com\/[^/]+\/image\/upload\//.test(art.image_url)) {
                const widths = [400, 800, 1200, 1600];
                if (knownSize && art.width < 1600) {
                    widths.splice(widths.findIndex(w => w >= art.width));
                    widths.push(art.width);
                }
                const thumbnail = w => art.image_url.replace('/image/upload/', `/image/upload/f_auto,q_auto,c_limit,w_${w}/`);
                // The container (including its max-width), not the viewport, selects the column count.
                img.sizes = `min(${100 / columns.length}vw, ${Math.ceil(1900 / columns.length)}px)`;
                img.srcset = widths.map(w => `${thumbnail(w)} ${w}w`).join(', ');
                img.src = thumbnail(widths[0]);
            } else {
                img.src = art.image_url;
            }
            img.alt = art.title;
            img.className = 'collage__image';

            // Fade-in when the image finishes loading, and cache intrinsic dimensions
            // in memory for older pieces that haven't been backfilled yet.
            const onImageReady = () => {
                if ((!art.width || !art.height) && img.naturalWidth > 0 && img.naturalHeight > 0) {
                    art.width = img.naturalWidth;
                    art.height = img.naturalHeight;
                }
                img.classList.add('loaded');
            };
            img.addEventListener('load', onImageReady);
            if (img.complete) onImageReady();

            const overlay = document.createElement('div');
            overlay.className = 'collage__overlay';

            const title = document.createElement('h3');
            title.className = 'collage__title';
            title.textContent = art.title;

            // Delete button (visible only in admin mode via CSS)
            const deleteBtn = document.createElement('button');
            deleteBtn.className = 'collage__delete-btn';
            deleteBtn.innerHTML = '<svg xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24" stroke="currentColor"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12" /></svg>';

            overlay.appendChild(title);
            item.appendChild(img);
            item.appendChild(overlay);
            item.appendChild(deleteBtn);

            const colIndex = heights.indexOf(Math.min(...heights));
            heights[colIndex] += img.height / img.width;
            columns[colIndex].appendChild(item);

            appearObserver.observe(item);

            if (observer) {
                observer.observe(item);
            }
        });
    }
}
