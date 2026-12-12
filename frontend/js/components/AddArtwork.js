import { syncScrollLock } from './modalScroll.js';

// Matches the API upload limit (10 MiB), which follows Cloudinary's Free plan image limit.
const MAX_IMAGE_BYTES = 10 * 1024 * 1024;
// Rounds up so a file just over the limit never reads as "10 MB".
const toMB = bytes => String(Math.ceil(bytes / (1024 * 1024) * 10) / 10);
// Add artwork modal with image upload (drag-and-drop or file picker)
export class AddArtwork {
    /**
     * @param {HTMLElement} modalElement - The modal's root DOM element
     * @param {Function} onAdd - Callback invoked with the artwork FormData on submit
     */
    constructor(modalElement, onAdd) {
        this.onAdd = onAdd;
        this._objectUrl = null;
        this.fileError = null;
        this.fileErrorOnly = false;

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
            // A lone size message should not turn on validation of the other fields.
            if (!this.errors.hidden && !this.fileErrorOnly) this.validate();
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
            if (!this.selectFile(file)) this.fileInput.value = '';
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
            if (!file || !file.type.startsWith('image/')) return;
            if (this.selectFile(file)) this.fileInput.files = e.dataTransfer.files;
            else this.fileInput.value = '';
            updateErrors();
        });
    }

    /**
     * Previews an image the API will accept, or rejects it with a size message.
     * Returns false when the caller must clear the file input.
     */
    selectFile(file) {
        const isImage = Boolean(file && file.type.startsWith('image/'));
        const tooLarge = isImage && file.size > MAX_IMAGE_BYTES;
        const hadFileErrorOnly = this.fileErrorOnly;
        this.fileError = tooLarge
            ? `The image is ${toMB(file.size)} MB. The maximum is ${toMB(MAX_IMAGE_BYTES)} MB.`
            : null;

        if (isImage && !tooLarge) this.loadPreview(file);
        else this.clearPreview();

        if (tooLarge && (this.errors.hidden || hadFileErrorOnly)) {
            this.fileErrorOnly = true;
            this.dropzone.setAttribute('aria-invalid', 'true');
            this.errors.textContent = this.fileError;
            this.errors.hidden = false;
        } else if (hadFileErrorOnly) {
            this.fileErrorOnly = false;
            this.dropzone.removeAttribute('aria-invalid');
            this.errors.hidden = true;
        }
        return isImage && !tooLarge;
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
        this.fileError = null;
        this.fileErrorOnly = false;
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
        this.fileErrorOnly = false;
        const messages = [];
        if (this.fileError) messages.push(this.fileError);
        if (missing.length) {
            messages.push('Please complete the following: ' + missing.map(([, , label]) => label).join(', ') + '.');
        }
        this.errors.hidden = !messages.length;
        this.errors.textContent = messages.join(' ');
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
