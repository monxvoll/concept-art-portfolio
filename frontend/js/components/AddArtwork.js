import { syncScrollLock } from './modalScroll.js';
// Add artwork modal with image upload (drag-and-drop or file picker)
export class AddArtwork {
    /**
     * @param {HTMLElement} modalElement - The modal's root DOM element
     * @param {Function} onAdd - Callback invoked with the artwork FormData on submit
     */
    constructor(modalElement, onAdd) {
        this.onAdd = onAdd;
        this._objectUrl = null;

        this.modal = modalElement;
        
        if (!this.modal) return;
        
        this.overlay = this.modal.querySelector('#add-artwork-overlay');
        this.closeBtn = this.modal.querySelector('#add-artwork-close');
        this.form = this.modal.querySelector('#add-artwork-form');
        this.dropzone = this.modal.querySelector('#add-artwork-dropzone');
        this.fileInput = this.modal.querySelector('#add-artwork-file');
        this.preview = this.modal.querySelector('#add-artwork-preview');
        this.placeholder = this.modal.querySelector('#add-artwork-placeholder');

        this.titleInput = this.modal.querySelector('#add-artwork-title');
        this.projectInput = this.modal.querySelector('#add-artwork-project');
        this.categorySelect = this.modal.querySelector('#add-artwork-category');
        this.dateInput = this.modal.querySelector('#add-artwork-date');
        this.descriptionInput = this.modal.querySelector('#add-artwork-description');

        this.errors = this.modal.querySelector('#add-artwork-errors');
        this.initEvents();
    }

    initEvents() {
        document.addEventListener('adminModeActivated', () => {
            if (typeof SlimSelect !== 'undefined' && !this.slimSelect) {
                this.slimSelect = new SlimSelect({
                    select: this.categorySelect,
                    settings: { showSearch: false, closeOnSelect: true },
                    events: {
                        afterChange: () => {
                            if (!this.errors.hidden) this.validate();
                            if (document.activeElement) document.activeElement.blur();
                        }
                    }
                });
            }

            if (typeof flatpickr !== 'undefined' && !this.flatpickr) {
                this.flatpickr = flatpickr(this.dateInput, {
                    dateFormat: 'Y-m-d',
                    maxDate: 'today',
                    disableMobile: true,
                });
            }
        });

        document.addEventListener('adminModeDeactivated', () => {
            if (!this.modal.classList.contains('hidden')) this.close();
        });

        this.closeBtn.addEventListener('click', () => this.close());
        this.overlay.addEventListener('click', () => this.close());

        this.form.addEventListener('submit', (e) => {
            e.preventDefault();
            this.submit();
        });

        this.categorySelect.addEventListener('change', () => {
            this.categorySelect.blur();
        });

        const updateErrors = () => {
            if (!this.errors.hidden) this.validate();
        };
        this.form.addEventListener('input', updateErrors);
        this.form.addEventListener('change', updateErrors);

        this.dropzone.addEventListener('keydown', e => {
            if (e.key === ' ' || e.key === 'Enter') {
                e.preventDefault();
                this.fileInput.click();
            }
        });

        // -- Image upload --

        this.dropzone.addEventListener('click', () => {
            this.fileInput.click();
        });

        this.fileInput.addEventListener('change', (e) => {
            const file = e.target.files[0];
            if (file && file.type.startsWith('image/')) {
                this.loadPreview(file);
            } else {
                this.fileInput.value = '';
                this.clearPreview();
            }
            updateErrors();
        });

        this.dropzone.addEventListener('dragover', (e) => {
            e.preventDefault();
            this.dropzone.classList.add('drag-over');
        });

        this.dropzone.addEventListener('dragleave', (e) => {
            if (!this.dropzone.contains(e.relatedTarget)) {
                this.dropzone.classList.remove('drag-over');
            }
        });

        this.dropzone.addEventListener('drop', (e) => {
            e.preventDefault();
            this.dropzone.classList.remove('drag-over');
            const file = e.dataTransfer.files[0];
            if (file && file.type.startsWith('image/')) {
                this.fileInput.files = e.dataTransfer.files;
                this.loadPreview(file);
                updateErrors();
            }
        });
    }

    loadPreview(file) {
        if (this._objectUrl) {
            URL.revokeObjectURL(this._objectUrl);
        }
        this._objectUrl = URL.createObjectURL(file);
        this.preview.src = this._objectUrl;
        this.preview.classList.remove('hidden');
        this.placeholder.classList.add('hidden');
    }

    open() {
        this.modal.inert = false;
        this.modal.classList.remove('hidden');
        document.body.classList.add('modal-open');
        setTimeout(() => this.titleInput.focus(), 100);
    }

    close() {
        this.modal.inert = true;
        if (this.slimSelect) this.slimSelect.close();
        if (this.flatpickr) this.flatpickr.close();
        this.modal.classList.add('hidden');
        syncScrollLock();
        this.reset();
    }

    reset() {
        this.errors.hidden = true;
        this.modal.querySelectorAll('[aria-invalid]').forEach(el => el.removeAttribute('aria-invalid'));
        this.fileInput.value = '';
        this.form.reset();
        if (this.slimSelect) this.slimSelect.setSelected('');
        if (this.flatpickr) this.flatpickr.clear();
        this.clearPreview();
    }

    clearPreview() {
        this.preview.removeAttribute('src');
        this.preview.classList.add('hidden');
        this.placeholder.classList.remove('hidden');
        if (this._objectUrl) {
            URL.revokeObjectURL(this._objectUrl);
            this._objectUrl = null;
        }
    }

    validate(focus = false) {
        const category = this.form.querySelector('.ss-main') || this.categorySelect;
        const fields = [
            [this.titleInput, this.titleInput.value.trim(), 'title'],
            [category, this.categorySelect.value, 'category'],
            [this.dateInput, this.dateInput.value, 'artwork date'],
            [this.descriptionInput, this.descriptionInput.value.trim(), 'description'],
            [this.dropzone, this.fileInput.files.length, 'image']
        ];
        const missing = fields.filter(([, value]) => !value);
        for (const [element, value] of fields) {
            if (value) element.removeAttribute('aria-invalid');
            else element.setAttribute('aria-invalid', 'true');
        }
        this.errors.hidden = !missing.length;
        this.errors.textContent = missing.length
            ? 'Please complete the following: ' + missing.map(([, , label]) => label).join(', ') + '.'
            : '';
        if (focus && missing.length) missing[0][0].focus();
        return !missing.length;
    }

    async submit() {
        if (!this.validate(true)) return;
        const title = this.titleInput.value.trim();
        const project = this.projectInput.value.trim() || "";
        const category = this.categorySelect.value;
        const file = this.fileInput.files[0];
        const artwork_date = this.dateInput.value;
        const description = this.descriptionInput.value.trim();

        const formData = new FormData();
        formData.append('title', title);
        if (project) formData.append('project', project);
        formData.append('category', category);
        formData.append('artwork_date', artwork_date);
        formData.append('description', description);
        formData.append('image', file);

        const btn = this.form.querySelector('button[type="submit"]');
        const originalText = btn.textContent;
        btn.textContent = 'Adding...';
        btn.disabled = true;

        try {
            if (this.onAdd) await this.onAdd(formData);
            btn.textContent = 'Added!';
            btn.classList.add('success');
            setTimeout(() => {
                btn.textContent = originalText;
                btn.classList.remove('success');
                btn.disabled = false;
                this.close();
            }, 600);
        } catch (e) {
            btn.textContent = originalText;
            btn.disabled = false;
            console.error(e);
        }
    }
}
