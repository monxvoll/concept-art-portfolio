export function syncScrollLock() {
    document.body.classList.toggle('modal-open', Boolean(document.querySelector('.modal:not(.hidden)')));
}
