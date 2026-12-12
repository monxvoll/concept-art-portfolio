// Accessible dark project-suggestion dropdown that shows all existing projects
// even when an input already holds a value (unlike native <datalist>).

let allProjects = [];
const instances = [];

export function setProjectSuggestions(names) {
    allProjects = Array.isArray(names) ? [...names] : [];
    for (const inst of instances) {
        inst.refreshIfOpen();
    }
}

export function attachProjectSuggest(input) {
    if (!input) return null;

    const menu = document.createElement('ul');
    menu.className = 'project-suggest';
    menu.setAttribute('role', 'listbox');
    menu.hidden = true;
    document.body.appendChild(menu);

    let visibleItems = [];
    let activeIndex = -1;
    let filterByInput = false;

    const close = () => {
        if (menu.hidden) return;
        menu.hidden = true;
        activeIndex = -1;
    };

    const positionMenu = () => {
        const rect = input.getBoundingClientRect();
        const viewportH = document.documentElement.clientHeight || window.innerHeight;

        // Measure the fixed-positioning origin directly so CSS scrollbar-gutter
        // (e.g. "stable both-edges") or visual viewport offsets never shift the menu.
        menu.style.left = '0px';
        menu.style.top = '0px';
        menu.style.bottom = 'auto';
        const origin = menu.getBoundingClientRect();

        const spaceBelow = viewportH - rect.bottom - 8;
        const spaceAbove = rect.top - 8;
        const openAbove = spaceBelow < 180 && spaceAbove > spaceBelow;
        const maxHeight = Math.max(96, Math.min(220, openAbove ? spaceAbove : spaceBelow));

        menu.style.width = `${rect.width}px`;
        menu.style.maxHeight = `${maxHeight}px`;
        menu.style.left = `${rect.left - origin.left}px`;

        if (openAbove) {
            menu.style.top = `${rect.top - origin.top - menu.offsetHeight - 4}px`;
        } else {
            menu.style.top = `${rect.bottom - origin.top + 4}px`;
        }
    };

    const syncHighlight = () => {
        const children = menu.children;
        for (let i = 0; i < children.length; i++) {
            const active = i === activeIndex;
            children[i].classList.toggle('is-highlighted', active);
            if (active) children[i].scrollIntoView({ block: 'nearest' });
        }
    };

    const selectValue = value => {
        input.value = value;
        input.dispatchEvent(new Event('input', { bubbles: true }));
        input.dispatchEvent(new Event('change', { bubbles: true }));
        close();
    };

    const render = () => {
        const current = input.value.trim().toLowerCase();
        visibleItems = filterByInput && current
            ? allProjects.filter(name => name.toLowerCase().includes(current))
            : [...allProjects];

        if (visibleItems.length === 0) {
            close();
            return;
        }

        const items = visibleItems.map((name, index) => {
            const li = document.createElement('li');
            li.className = 'project-suggest__option';
            li.setAttribute('role', 'option');
            if (name.toLowerCase() === current) {
                li.classList.add('is-selected');
            }
            li.textContent = name;
            li.addEventListener('pointerdown', e => {
                e.preventDefault();
                selectValue(name);
            });
            li.addEventListener('pointerenter', () => {
                activeIndex = index;
                syncHighlight();
            });
            return li;
        });

        menu.replaceChildren(...items);
        if (activeIndex >= visibleItems.length) activeIndex = -1;
        syncHighlight();
        menu.hidden = false;
        positionMenu();
    };

    const open = shouldFilter => {
        if (!document.body.classList.contains('admin-mode')) return;
        filterByInput = shouldFilter;
        activeIndex = -1;
        render();
    };

    input.addEventListener('focus', () => open(false));
    input.addEventListener('click', () => {
        if (menu.hidden) open(false);
    });
    input.addEventListener('input', () => open(true));
    input.addEventListener('blur', () => close());

    input.addEventListener('keydown', e => {
        if (e.key === 'ArrowDown') {
            if (menu.hidden) {
                open(false);
            }
            if (!menu.hidden && visibleItems.length > 0) {
                e.preventDefault();
                activeIndex = (activeIndex + 1) % visibleItems.length;
                syncHighlight();
            }
            return;
        }
        if (e.key === 'ArrowUp' && !menu.hidden && visibleItems.length > 0) {
            e.preventDefault();
            activeIndex = (activeIndex - 1 + visibleItems.length) % visibleItems.length;
            syncHighlight();
            return;
        }
        if (e.key === 'Enter' && !menu.hidden && activeIndex >= 0 && activeIndex < visibleItems.length) {
            e.preventDefault();
            selectValue(visibleItems[activeIndex]);
            return;
        }
        if (e.key === 'Escape' && !menu.hidden) {
            e.preventDefault();
            close();
        }
    });

    document.addEventListener('pointerdown', e => {
        if (!menu.hidden && e.target !== input && !menu.contains(e.target)) {
            close();
        }
    });

    window.addEventListener('scroll', e => {
        if (!menu.hidden && !menu.contains(e.target)) {
            close();
        }
    }, true);

    window.addEventListener('resize', () => {
        if (!menu.hidden) positionMenu();
    });

    document.addEventListener('adminModeDeactivated', close);

    const instance = {
        close,
        refreshIfOpen: () => {
            if (!menu.hidden) render();
        }
    };
    instances.push(instance);
    return instance;
}
