const assert = require('node:assert/strict');
const test = require('node:test');
const { chromium } = require('playwright');

const baseURL = process.env.BASE_URL || 'http://127.0.0.1:8080';

async function createList(page, name) {
    await page.goto(baseURL, { waitUntil: 'networkidle' });
    await page.locator('[data-testid="create-list-button"]:visible').first().click();

    const modal = page.locator('.fixed.inset-0').filter({ has: page.locator('form') }).first();
    await modal.locator('input[type="text"]').fill(name);
    await modal.locator('form button[type="submit"]').click();

    const row = page.locator('#lists-container [id^="home-list-"]').filter({ hasText: name }).first();
    await row.waitFor({ state: 'visible' });
    return row;
}

function uniqueListName(prefix) {
    return `CI ${prefix} ${process.pid} ${Date.now()}`;
}

async function getUniqueSectionNames(page) {
    return page.locator('#sections-list [data-section-id]').evaluateAll(elements => {
        const sections = new Map();
        for (const element of elements) {
            const id = element.dataset.sectionId;
            const name = element.querySelector('h3')?.textContent.trim();
            if (id && name) sections.set(id, name);
        }
        return [...sections.values()];
    });
}

test('list setup presets create the selected hardware store sections', async () => {
    const browser = await chromium.launch({ headless: true });
    try {
        const page = await browser.newPage({ viewport: { width: 390, height: 844 }, isMobile: true });
        const name = uniqueListName('Hardware Setup');
        await page.goto(baseURL, { waitUntil: 'networkidle' });
        await page.locator('[data-testid="create-list-button"]:visible').first().click();

        const modal = page.locator('.fixed.inset-0').filter({ has: page.locator('form') }).first();
        await modal.locator('[data-list-type="hardware"]').click();
        await modal.locator('input[data-section-name="Lumber"]').uncheck();
        await modal.locator('input[data-section-name="Clothing"]').check();
        await page.evaluate(() => {
            const component = Alpine.$data(document.querySelector('[x-data="homePage()"]'));
            component.sectionLabel = section => `Localized ${section}`;
        });
        await modal.locator('input[type="text"]').fill(name);
        await modal.locator('form button[type="submit"]').click();
        await modal.waitFor({ state: 'hidden' });

        const row = page.locator('#lists-container [id^="home-list-"]').filter({ hasText: name }).first();
        await row.waitFor({ state: 'visible' });
        await row.locator('a[href^="/lists/"]').filter({ hasText: name }).click();
        await page.waitForURL(/\/lists\/\d+/);
        const sections = page.locator('#sections-list');
        await page.waitForFunction(() => {
            const names = Array.from(document.querySelectorAll('#sections-list [data-section-id]'))
                .map(section => section.querySelector('h3')?.textContent.trim());
            return names.includes('Tools') && names.includes('Plumbing') && names.includes('Clothing');
        });
        const sectionNames = await sections.locator('[data-section-id] h3').allTextContents();
        assert.ok(sectionNames.includes('Tools'));
        assert.ok(sectionNames.includes('Plumbing'));
        assert.ok(sectionNames.includes('Clothing'));
        assert.ok(!sectionNames.includes('Lumber'));
    } finally {
        await browser.close();
    }
});

test('list setup cannot be dismissed during a real pending submission', async () => {
    const browser = await chromium.launch({ headless: true });
    try {
        const page = await browser.newPage({ viewport: { width: 390, height: 844 }, isMobile: true });
        const name = uniqueListName('Protected Setup');
        await page.goto(baseURL, { waitUntil: 'networkidle' });
        await page.locator('[data-testid="create-list-button"]:visible').first().click();

        const modal = page.locator('.fixed.inset-0').filter({ has: page.locator('form') }).first();
        await modal.locator('[data-list-type="hardware"]').click();
        await modal.locator('input[data-section-name="Lumber"]').uncheck();
        await modal.locator('input[data-section-name="Clothing"]').check();
        await modal.locator('input[type="text"]').fill(name);
        await page.waitForFunction(() => {
            const component = Alpine.$data(document.querySelector('[x-data="homePage()"]'));
            return !!component._crudReady && !!component._crud;
        });

        await page.evaluate(() => {
            const component = Alpine.$data(document.querySelector('[x-data="homePage()"]'));
            const mutateMany = component._crud.mutateMany.bind(component._crud);
            window.__submittedOperations = null;
            window.__releaseSubmission = null;
            component._crud.mutateMany = async operations => {
                window.__submittedOperations = operations;
                await new Promise(resolve => { window.__releaseSubmission = resolve; });
                return mutateMany(operations);
            };
        });

        await modal.locator('form button[type="submit"]').click();
        await page.waitForFunction(() => window.__submittedOperations !== null);

        await modal.locator('.absolute.inset-0').click({ position: { x: 5, y: 5 } });
        await modal.getByRole('button', { name: /cancel/i }).click();
        assert.equal(await modal.isVisible(), true, 'backdrop and cancel dismissal must be blocked while the durable write is pending');

        const pendingSetup = await page.evaluate(() => {
            const component = Alpine.$data(document.querySelector('[x-data="homePage()"]'));
            return {
                isSubmittingList: component.isSubmittingList,
                showNewListModal: component.showNewListModal,
                selectedSections: [...component.selectedSections],
                submittedSections: window.__submittedOperations.filter(operation => operation.entity === 'section').map(operation => operation.values.name)
            };
        });
        assert.equal(pendingSetup.isSubmittingList, true);
        assert.equal(pendingSetup.showNewListModal, true);
        assert.ok(pendingSetup.selectedSections.includes('Clothing'));
        assert.ok(!pendingSetup.selectedSections.includes('Lumber'));
        assert.ok(pendingSetup.submittedSections.includes('Clothing'));
        assert.ok(!pendingSetup.submittedSections.includes('Lumber'));

        await page.evaluate(() => window.__releaseSubmission());
        await modal.waitFor({ state: 'hidden' });

        const row = page.locator('#lists-container [id^="home-list-"]').filter({ hasText: name }).first();
        await row.waitFor({ state: 'visible' });
        await row.locator('a[href^="/lists/"]').filter({ hasText: name }).click();
        await page.waitForURL(/\/lists\/\d+/);
        await page.waitForFunction(() => {
            const names = Array.from(document.querySelectorAll('#sections-list [data-section-id]'))
                .map(section => section.querySelector('h3')?.textContent.trim());
            return names.includes('Clothing') && names.includes('Tools');
        });
        const sectionNames = await page.locator('#sections-list [data-section-id] h3').allTextContents();
        assert.ok(sectionNames.includes('Clothing'));
        assert.ok(!sectionNames.includes('Lumber'));
    } finally {
        await browser.close();
    }
});
test('a failed atomic preset write leaves no partial list and can be retried', async () => {
    const browser = await chromium.launch({ headless: true });
    try {
        const page = await browser.newPage({ viewport: { width: 390, height: 844 }, isMobile: true });
        const failedName = uniqueListName('Failed Atomic Setup');
        const replacementName = uniqueListName('Recovered Atomic Setup');
        await page.goto(baseURL, { waitUntil: 'networkidle' });
        await page.waitForFunction(() => {
            const component = Alpine.$data(document.querySelector('[x-data="homePage()"]'));
            return component._crudReady && component._crud?.storage?.compareAndSetMetadata;
        });
        const initialSectionIDs = await page.evaluate(() => Alpine.$data(document.querySelector('[x-data="homePage()"]')).crudState().sections.map(section => section.id));
        await page.locator('[data-testid="create-list-button"]:visible').first().click();

        const modal = page.locator('.fixed.inset-0').filter({ has: page.locator('form') }).first();
        await modal.locator('[data-list-type="hardware"]').click();
        await modal.locator('input[type="text"]').fill(failedName);
        await page.evaluate(() => {
            const component = Alpine.$data(document.querySelector('[x-data="homePage()"]'));
            const storage = component._crud.storage;
            const compareAndSet = storage.compareAndSetMetadata.bind(storage);
            component.__restoreCompareAndSet = () => { storage.compareAndSetMetadata = compareAndSet; };
            storage.compareAndSetMetadata = async (key, expectedRevision, value) => {
                if (value?.operations?.some(operation => operation.entity === 'section')) {
                    throw new Error('Simulated IndexedDB transaction failure');
                }
                return compareAndSet(key, expectedRevision, value);
            };
        });

        await modal.locator('form button[type="submit"]').click();
        await page.waitForFunction(() => {
            const component = Alpine.$data(document.querySelector('[x-data="homePage()"]'));
            return !component.isSubmittingList && !!component.listNameError;
        });
        const failedState = await page.evaluate(({ name, initialSectionIDs }) => {
            const component = Alpine.$data(document.querySelector('[x-data="homePage()"]'));
            component.__restoreCompareAndSet();
            delete component.__restoreCompareAndSet;
            return {
                lists: component.crudState().lists.filter(list => list.name === name),
                newSections: component.crudState().sections.filter(section => !initialSectionIDs.includes(section.id))
            };
        }, { name: failedName, initialSectionIDs });
        assert.equal(failedState.lists.length, 0, 'the failed write must not leave a parent list');
        assert.equal(failedState.newSections.length, 0, 'the failed write must not leave child sections');

        await modal.locator('input[type="text"]').fill(replacementName);
        await modal.locator('form button[type="submit"]').click();
        await modal.waitFor({ state: 'hidden' });

        const row = page.locator('#lists-container [id^="home-list-"]').filter({ hasText: replacementName }).first();
        await row.waitFor({ state: 'visible' });
        await row.locator('a[href^="/lists/"]').filter({ hasText: replacementName }).click();
        await page.waitForURL(/\/lists\/\d+/);
        const sectionNames = await getUniqueSectionNames(page);
        assert.equal(sectionNames.length, 11, `the successful retry should create all ten selected sections plus Uncategorized; got: ${sectionNames.join(', ')}`);
        assert.ok(!await page.locator('#lists-container').getByText(failedName, { exact: true }).count());
    } finally {
        await browser.close();
    }
});

test('retrying a failed setup applies the edited list name and icon', async () => {
    const browser = await chromium.launch({ headless: true });
    try {
        const page = await browser.newPage({ viewport: { width: 390, height: 844 }, isMobile: true });
        const originalName = uniqueListName('Retry Original');
        const updatedName = uniqueListName('Retry Updated');
        await page.goto(baseURL, { waitUntil: 'networkidle' });
        await page.locator('[data-testid="create-list-button"]:visible').first().click();

        const modal = page.locator('.fixed.inset-0').filter({ has: page.locator('form') }).first();
        await modal.locator('[data-list-type="hardware"]').click();
        await modal.locator('input[type="text"]').fill(originalName);
        await page.evaluate(() => {
            const component = Alpine.$data(document.querySelector('[x-data="homePage()"]'));
            const batch = component.crudBatch.bind(component);
            component.__testOriginalCrudBatch = batch;
            component.crudBatch = async operations => {
                if (operations.some(operation => operation.entity === 'section')) {
                    throw new Error('Simulated section creation failure');
                }
                return batch(operations);
            };
        });

        await modal.locator('form button[type="submit"]').click();
        await page.waitForFunction(() => {
            const component = Alpine.$data(document.querySelector('[x-data="homePage()"]'));
            return !component.isSubmittingList && !!component.listNameError;
        });

        await page.evaluate(name => {
            const component = Alpine.$data(document.querySelector('[x-data="homePage()"]'));
            component.listName = name;
            component.selectedIcon = '🛠️';
            component.crudBatch = component.__testOriginalCrudBatch;
            delete component.__testOriginalCrudBatch;
        }, updatedName);
        await modal.locator('form button[type="submit"]').click();
        await modal.waitFor({ state: 'hidden' });

        const row = page.locator('#lists-container [id^="home-list-"]').filter({ hasText: updatedName }).first();
        await row.waitFor({ state: 'visible' });
        assert.equal((await row.locator('.home-list-icon').textContent()).trim(), '🛠️');
        assert.equal(await page.locator('#lists-container').getByText(originalName, { exact: true }).count(), 0);
    } finally {
        await browser.close();
    }
});

test('blank list setup creates no sections and ignores duplicate submissions', async () => {
    const browser = await chromium.launch({ headless: true });
    try {
        const page = await browser.newPage({ viewport: { width: 390, height: 560 }, isMobile: true });
        const name = uniqueListName('Blank Setup');
        await page.goto(baseURL, { waitUntil: 'networkidle' });
        await page.locator('[data-testid="create-list-button"]:visible').first().click();

        const modal = page.locator('.fixed.inset-0').filter({ has: page.locator('form') }).first();
        const modalPanel = modal.locator('div.relative.bg-white').first();
        await modalPanel.waitFor({ state: 'visible' });
        await page.waitForFunction(() => {
            const panel = document.querySelector('.fixed.inset-0 div.relative.bg-white');
            return panel && panel.getBoundingClientRect().height > 0;
        });
        const panelMetrics = await modalPanel.evaluate(element => ({
            height: element.getBoundingClientRect().height,
            maxHeight: getComputedStyle(element).maxHeight,
            scrollHeight: element.scrollHeight,
            clientHeight: element.clientHeight
        }));
        assert.ok(panelMetrics.maxHeight !== 'none', 'the setup panel should have a viewport-relative maximum height');
        assert.ok(panelMetrics.height <= 560, 'the setup panel should fit within a short phone viewport');
        assert.ok(panelMetrics.scrollHeight > panelMetrics.clientHeight, 'the setup panel should scroll when its contents exceed the viewport');

        await modal.locator('[data-list-type="blank"]').click();
        assert.equal(await modal.locator('input[data-section-name]:checked').count(), 0);
        await modal.locator('input[type="text"]').fill(name);
        await modal.locator('form button[type="submit"]').evaluate(button => {
            button.click();
            button.click();
        });

        await modal.waitFor({ state: 'hidden' });
        const row = page.locator('#lists-container [id^="home-list-"]').filter({ hasText: name });
        await row.waitFor({ state: 'visible' });
        assert.equal(await row.count(), 1, 'rapid duplicate submissions should create only one list');
        await row.locator('a[href^="/lists/"]').filter({ hasText: name }).click();
        await page.waitForURL(/\/lists\/\d+/);
        const sectionNames = await getUniqueSectionNames(page);
        assert.deepEqual(sectionNames, ['Uncategorized'], `a blank list should contain only its empty fallback section; got: ${sectionNames.join(', ')}`);
    } finally {
        await browser.close();
    }
});

test('a newly created list uses the compact row and remains navigable', async () => {
    const browser = await chromium.launch({ headless: true });
    try {
        const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
        const pageErrors = [];
        page.on('pageerror', error => pageErrors.push(error.message));

        const name = uniqueListName('Desktop');
        const row = await createList(page, name);
        assert.equal((await row.locator('.home-list-icon').textContent()).trim(), '🛒');

        const classes = await row.getAttribute('class');
        assert.match(classes, /border-0/);
        assert.match(classes, /shadow-none/);
        assert.match(classes, /rounded-none/);

        const listLink = row.locator('a[href^="/lists/"]').filter({ hasText: name });
        const href = await listLink.getAttribute('href');
        await listLink.click();
        await page.waitForURL(`**${href}`);
        assert.deepEqual(pageErrors, []);
    } finally {
        await browser.close();
    }
});

test('existing lists are rendered with compact rows on a fresh server response', async () => {
    const browser = await chromium.launch({ headless: true });
    try {
        const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
        const name = uniqueListName('Server Render');
        await createList(page, name);

        // The first visible row may use a temporary negative ID while its
        // offline-first create operation is syncing. The server assigns the
        // permanent positive ID, so identify the persisted row by its unique name.
        let serverHTML = '';
        for (let attempt = 0; attempt < 10; attempt++) {
            const response = await page.reload({ waitUntil: 'networkidle' });
            serverHTML = await response.text();
            if (serverHTML.includes(name) && /id="home-list-\d+"/.test(serverHTML)) break;
            await page.waitForTimeout(250);
        }
        assert.ok(serverHTML.includes(name), 'the initial HTML response contains the persisted list');
        const row = page.locator('#lists-container [id^="home-list-"]').filter({ hasText: name }).first();
        const serverRowId = await row.getAttribute('id');
        assert.match(serverRowId, /^home-list-\d+$/, 'the persisted list has a server-assigned positive row ID');
        assert.ok(serverHTML.includes(`id="${serverRowId}"`), 'the initial HTML response contains the persisted list row');
        assert.match(serverHTML, /data-progress-bar/);
        assert.match(serverHTML, /data-progress-percent/);
        await row.waitFor({ state: 'visible' });
        assert.equal((await row.locator('.home-list-icon').textContent()).trim(), '🛒');
        const classes = await row.getAttribute('class');
        assert.match(classes, /border-0/);
        assert.match(classes, /shadow-none/);
        assert.match(classes, /rounded-none/);
        assert.ok(await row.locator('[data-stats-count]').isVisible());
        assert.ok(await row.locator('[data-progress-bar]').count());
        assert.ok(await row.locator('[data-progress-percent]').count());
    } finally {
        await browser.close();
    }
});

test('the action menu is not clipped by the shared card on a phone viewport', async () => {
    const browser = await chromium.launch({ headless: true });
    try {
        const page = await browser.newPage({ viewport: { width: 390, height: 844 }, isMobile: true });
        const name = uniqueListName('Mobile');
        await createList(page, name);

        // Creating a list triggers an asynchronous offline sync and home-page refresh.
        // Reload after the mutation so this viewport test starts from a settled server render.
        await page.reload({ waitUntil: 'networkidle' });
        const row = page.locator('#lists-container [id^="home-list-"]').filter({ hasText: name }).first();
        await row.waitFor({ state: 'visible' });
        await row.scrollIntoViewIfNeeded();
        const menuButton = row.locator('div.relative > button');
        await menuButton.click();

        const menu = row.locator('[x-show="showActions"]').first();
        await menu.waitFor({ state: 'visible' });
        const menuBounds = await menu.boundingBox();
        assert.ok(menuBounds, 'the list action menu should have a rendered bounding box');
        assert.ok(menuBounds.x >= 0, 'the menu should not extend beyond the left edge');
        assert.ok(menuBounds.x + menuBounds.width <= 390, 'the menu should fit within the phone viewport');

        const container = page.locator('#lists-container');
        const containerBounds = await container.boundingBox();
        assert.ok(containerBounds);
        assert.ok(menuBounds.y + menuBounds.height > containerBounds.y + containerBounds.height,
            'the last row menu should extend beyond the shared card boundary');

        const overflow = await container.evaluate(element => {
            const style = getComputedStyle(element);
            return { x: style.overflowX, y: style.overflowY };
        });
        assert.equal(overflow.x, 'visible');
        assert.equal(overflow.y, 'visible');

        const visibleAtBottom = await menu.evaluate(element => {
            const rect = element.getBoundingClientRect();
            const x = Math.min(window.innerWidth - 1, rect.right - 8);
            const y = Math.min(window.innerHeight - 1, rect.bottom - 8);
            const hit = document.elementFromPoint(x, y);
            return !!hit && element.contains(hit);
        });
        assert.ok(visibleAtBottom, 'the menu remains hit-testable below the shared card boundary');
    } finally {
        await browser.close();
    }
});

test('the drag toggle appears exactly once and controls reordering on desktop and mobile', async () => {
    const browser = await chromium.launch({ headless: true });
    try {
        const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
        const name = uniqueListName('Sort Toolbar');
        const row = await createList(page, name);
        const listLink = row.locator('a[href^="/lists/"]').filter({ hasText: name });
        await listLink.click();
        await page.waitForURL(/\/lists\/\d+/);
        await page.locator('[data-list-id]').waitFor({ state: 'visible' });

        const sectionResponse = await page.request.post(`${baseURL}/sections`, { form: { name: 'Groceries' } });
        assert.equal(sectionResponse.status(), 200, 'a section can be created for the test list');
        const sectionHTML = await sectionResponse.text();
        const sectionID = sectionHTML.match(/data-section-id="([0-9]+)"/)?.[1];
        assert.ok(sectionID, 'the created section has an ID');
        const itemResponse = await page.request.post(`${baseURL}/items`, {
            form: { section_id: sectionID, name: 'Milk', quantity: '1' }
        });
        assert.equal(itemResponse.status(), 200, 'a draggable item can be created');
        await page.reload({ waitUntil: 'networkidle' });
        await page.locator('.drag-handle').first().waitFor({ state: 'visible' });

        const dragToggle = () => page.locator('button[aria-label="Toggle drag to reorder"]:visible');

        assert.equal(await dragToggle().count(), 1, 'desktop should show one drag toggle');
        assert.equal(await dragToggle().getAttribute('aria-pressed'), 'true');
        await dragToggle().click();
        await page.waitForFunction(() => document.querySelector('[data-list-id]')?.dataset.sortMode === 'disabled');
        assert.equal(await dragToggle().getAttribute('aria-pressed'), 'false');
        await page.waitForFunction(() => {
            const handles = Array.from(document.querySelectorAll('.drag-handle'));
            return handles.length > 0 && handles.every(handle => getComputedStyle(handle).display === 'none');
        });
        assert.equal(await page.locator('.drag-handle:visible').count(), 0, 'drag handles should be hidden when dragging is disabled');
        await dragToggle().click();
        await page.waitForFunction(() => document.querySelector('[data-list-id]')?.dataset.sortMode === 'manual');
        assert.equal(await dragToggle().getAttribute('aria-pressed'), 'true');
        await page.waitForFunction(() => Array.from(document.querySelectorAll('.drag-handle')).some(handle => getComputedStyle(handle).display !== 'none' && handle.getClientRects().length > 0));
        assert.ok(await page.locator('.drag-handle:visible').count() > 0, 'drag handles should return when dragging is enabled');

        await page.setViewportSize({ width: 390, height: 844 });
        assert.equal(await dragToggle().count(), 1, 'mobile should show one drag toggle');
    } finally {
        await browser.close();
    }
});

test('grouped sections render as one continuous list with plain headings and no empty sections', async () => {
    const browser = await chromium.launch({ headless: true });
    try {
        const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
        const name = uniqueListName('Unified Sections');
        const row = await createList(page, name);
        await row.locator('a[href^="/lists/"]').filter({ hasText: name }).click();
        await page.waitForURL(/\/lists\/\d+/);
        await page.locator('[data-list-id]').waitFor({ state: 'visible' });

        const sectionIDs = {};
        for (const sectionName of ['Produce', 'Empty Aisle', 'Dairy']) {
            const response = await page.request.post(`${baseURL}/sections`, { form: { name: sectionName } });
            assert.equal(response.status(), 200, `section ${sectionName} can be created`);
            sectionIDs[sectionName] = (await response.text()).match(/data-section-id="([0-9]+)"/)?.[1];
            assert.ok(sectionIDs[sectionName]);
        }

        await page.reload({ waitUntil: 'networkidle' });
        const surfaceBorder = () => page.locator('#sections-list').evaluate(el => getComputedStyle(el).borderTopWidth);
        assert.equal(await surfaceBorder(), '0px', 'with no items the empty state is not boxed in a list surface');

        for (const [sectionName, itemName] of [['Produce', 'Apples'], ['Produce', 'Bananas'], ['Dairy', 'Milk']]) {
            const response = await page.request.post(`${baseURL}/items`, { form: { section_id: sectionIDs[sectionName], name: itemName } });
            assert.equal(response.status(), 200, `item ${itemName} can be created`);
        }

        for (const viewport of [{ width: 1280, height: 900 }, { width: 390, height: 844 }]) {
            await page.setViewportSize(viewport);
            await page.reload({ waitUntil: 'networkidle' });
            await page.locator('.shopping-item').first().waitFor({ state: 'visible' });

            const layout = await page.evaluate(ids => {
                const list = document.getElementById('sections-list');
                const style = el => getComputedStyle(el);
                const section = id => document.getElementById(`section-${id}`);
                const produce = section(ids.Produce), empty = section(ids['Empty Aisle']), dairy = section(ids.Dairy);
                const heading = produce.querySelector('h3');
                const itemName = produce.querySelector('.item-name');
                const rows = Array.from(list.querySelectorAll('.active-items > .shopping-item'));
                return {
                    surfaceBorder: style(list).borderTopWidth,
                    surfaceBackground: style(list).backgroundColor,
                    sections: [produce, dairy].map(el => ({
                        left: style(el).borderLeftWidth,
                        radius: style(el).borderTopLeftRadius,
                        background: style(el).backgroundColor,
                        marginBottom: style(el).marginBottom,
                        top: style(el).borderTopWidth
                    })),
                    emptyDisplay: style(empty).display,
                    headingSize: parseFloat(style(heading).fontSize),
                    headingWeight: Number(style(heading).fontWeight),
                    itemSize: parseFloat(style(itemName).fontSize),
                    rowWidths: rows.map(el => Math.round(el.getBoundingClientRect().width)),
                    listInnerWidth: Math.round(list.clientWidth),
                    separator: style(produce.querySelector('.active-items > .shopping-item + .shopping-item')).borderTopWidth,
                    gap: Math.round(dairy.getBoundingClientRect().top - produce.getBoundingClientRect().bottom),
                    overflow: document.documentElement.scrollWidth > document.documentElement.clientWidth
                };
            }, sectionIDs);

            const label = `${viewport.width}px`;
            assert.equal(layout.surfaceBorder, '1px', `${label}: one shared list surface`);
            assert.notEqual(layout.surfaceBackground, 'rgba(0, 0, 0, 0)', `${label}: the shared surface has a background`);
            for (const section of layout.sections) {
                assert.equal(section.left, '0px', `${label}: sections are not individually boxed`);
                assert.equal(section.radius, '0px', `${label}: sections have no card corners`);
                assert.equal(section.background, 'rgba(0, 0, 0, 0)', `${label}: sections have no card background`);
                assert.equal(section.marginBottom, '0px', `${label}: no card gap between sections`);
            }
            assert.equal(layout.sections[0].top, '0px', `${label}: the first section needs no divider`);
            assert.equal(layout.sections[1].top, '1px', `${label}: a divider separates consecutive sections`);
            assert.ok(Math.abs(layout.gap) <= 1, `${label}: sections follow each other without extra spacing (gap ${layout.gap}px)`);
            assert.equal(layout.emptyDisplay, 'none', `${label}: empty sections are not rendered`);
            assert.ok(layout.headingSize > layout.itemSize, `${label}: headings are slightly larger than item names`);
            assert.ok(layout.headingWeight >= 600, `${label}: headings are bolder than item names`);
            assert.equal(layout.separator, '1px', `${label}: items keep subtle row separators`);
            assert.ok(layout.rowWidths.every(width => Math.abs(width - layout.listInnerWidth) <= 1), `${label}: item rows are full width`);
            assert.equal(layout.overflow, false, `${label}: no horizontal page scroll`);
        }
    } finally {
        await browser.close();
    }
});

// Opens a new list holding the given sections and items, created through the
// same HTTP endpoints the app uses, and returns their IDs.
async function openGroupedList(page, prefix, spec) {
    const name = uniqueListName(prefix);
    const row = await createList(page, name);
    await row.locator('a[href^="/lists/"]').filter({ hasText: name }).click();
    await page.waitForURL(/\/lists\/\d+/);
    await page.locator('[data-list-id]').waitFor({ state: 'visible' });
    const listID = await page.locator('[data-list-id]').getAttribute('data-list-id');
    const sections = {}, items = {};
    for (const section of spec) {
        const response = await page.request.post(`${baseURL}/sections`, { form: { name: section.name } });
        assert.equal(response.status(), 200, `section ${section.name} can be created`);
        sections[section.name] = (await response.text()).match(/data-section-id="([0-9]+)"/)?.[1];
        assert.ok(sections[section.name]);
        for (const item of section.items || []) {
            const created = await page.request.post(`${baseURL}/items`, { form: { section_id: sections[section.name], name: item.name } });
            assert.equal(created.status(), 200, `item ${item.name} can be created`);
            items[item.name] = (await created.text()).match(/data-item-id="([0-9]+)"/)?.[1];
            assert.ok(items[item.name]);
            if (item.completed) {
                assert.equal((await page.request.post(`${baseURL}/items/${items[item.name]}/toggle`, { form: { completed: 'true' } })).status(), 200);
            }
            if (item.uncertain) {
                assert.equal((await page.request.post(`${baseURL}/items/${items[item.name]}/uncertain`)).status(), 200);
            }
        }
    }
    await reloadList(page);
    return { listID, sections, items };
}

async function reloadList(page) {
    await page.reload({ waitUntil: 'networkidle' });
    await page.locator('#sections-list .shopping-item').first().waitFor({ state: 'attached' });
}

function listComponent(page) {
    return {
        call: (method, ...args) => page.evaluate(([method, args]) => Alpine.$data(document.querySelector('[data-list-id]'))[method](...args), [method, args]),
        get: key => page.evaluate(key => Alpine.$data(document.querySelector('[data-list-id]'))[key], key)
    };
}

function sectionState(page, id) {
    return page.evaluate(id => {
        const section = document.getElementById(`section-${id}`);
        const style = getComputedStyle(section);
        const footer = section.querySelector('.completed-wrapper');
        return {
            display: style.display,
            top: style.borderTopWidth,
            footerTop: footer ? getComputedStyle(footer).borderTopWidth : null
        };
    }, id);
}

test('a fully bought section is hidden while bought items are hidden, without a doubled divider', async () => {
    const browser = await chromium.launch({ headless: true });
    try {
        const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
        const { listID, sections, items } = await openGroupedList(page, 'Bought Section', [
            { name: 'Produce', items: [{ name: 'Apples' }] },
            { name: 'Bakery', items: [{ name: 'Bread', completed: true }] },
            { name: 'Dairy', items: [{ name: 'Milk' }] }
        ]);
        const app = listComponent(page);
        assert.equal(await app.get('showCompleted'), true);

        // Shown bought items: the footer sits straight under the header, whose
        // own bottom border already separates them.
        assert.deepEqual(await sectionState(page, sections.Bakery), { display: 'block', top: '1px', footerTop: '0px' });

        // Locally rendered page with bought items hidden.
        assert.equal((await page.request.post(`${baseURL}/lists/${listID}/toggle-completed`)).status(), 200);
        await reloadList(page);
        assert.equal(await app.get('showCompleted'), false);
        assert.equal((await sectionState(page, sections.Bakery)).display, 'none', 'no bare header for a fully bought section');
        assert.equal((await sectionState(page, sections.Dairy)).top, '1px', 'one divider between the remaining sections');

        // Ticking the last active item of a section hides it too.
        await app.call('toggleItem', Number(items.Milk), Number(sections.Dairy));
        await page.waitForFunction(id => getComputedStyle(document.getElementById(`section-${id}`)).display === 'none', sections.Dairy);
        assert.equal((await sectionState(page, sections.Produce)).display, 'block');

        // Toggling bought items on and off through the app: the list page
        // stores the change locally and re-renders every section itself.
        await app.call('toggleShowCompleted', Number(listID));
        assert.equal(await app.get('showCompleted'), true);
        assert.equal((await sectionState(page, sections.Bakery)).display, 'block', 'bought items shown again');
        assert.equal((await sectionState(page, sections.Dairy)).display, 'block');
        await app.call('toggleItem', Number(items.Milk), Number(sections.Dairy));
        await app.call('toggleShowCompleted', Number(listID));
        assert.equal(await app.get('showCompleted'), false);
        assert.equal((await sectionState(page, sections.Bakery)).display, 'none', 'the re-rendered list hides the fully bought section');
        assert.deepEqual(
            [(await sectionState(page, sections.Produce)).display, (await sectionState(page, sections.Dairy)).display, (await sectionState(page, sections.Dairy)).top],
            ['block', 'block', '1px']
        );
    } finally {
        await browser.close();
    }
});

test('search filtering keeps one divider between visible sections and hides the surface with no matches', async () => {
    const browser = await chromium.launch({ headless: true });
    try {
        const page = await browser.newPage({ viewport: { width: 390, height: 844 } });
        const { sections, items } = await openGroupedList(page, 'Search Sections', [
            // More than five items, so the search bar is offered.
            { name: 'Produce', items: [{ name: 'Apples' }, { name: 'Carrots' }, { name: 'Leeks' }, { name: 'Onions' }] },
            { name: 'Bakery', items: [{ name: 'Zebra cake' }] },
            { name: 'Dairy', items: [{ name: 'Zebra milk' }] }
        ]);
        const surfaceBorder = () => page.locator('#sections-list').evaluate(el => getComputedStyle(el).borderTopWidth);
        const search = page.locator('input[x-model="searchQuery"]');

        // While the debounced results are pending, the previous view stays
        // put. Freeze the page's timers so the check runs before the debounce.
        const app = listComponent(page);
        await page.clock.install();
        await page.clock.pauseAt(new Date(Date.now() + 60_000));
        await search.fill('Ze');
        assert.equal(await app.get('searchQuery'), 'Ze');
        assert.equal(await app.call('isSectionVisible', Number(sections.Produce)), true, 'no flash of an empty list while results are pending');
        assert.equal(await app.call('isItemVisible', Number(items.Apples)), true);
        assert.equal((await sectionState(page, sections.Produce)).display, 'block');
        assert.equal(await surfaceBorder(), '1px');
        // Past the debounce the results apply.
        await page.clock.runFor(1000);
        assert.equal(await app.call('isSectionVisible', Number(sections.Produce)), false);
        assert.equal(await app.call('isItemVisible', Number(items.Apples)), false);
        assert.equal(await app.call('isSectionVisible', Number(sections.Bakery)), true);
        assert.equal((await sectionState(page, sections.Produce)).display, 'none', 'filtered out once the results arrive');
        await page.clock.resume();

        await search.fill('Zebra');
        await page.waitForFunction(id => getComputedStyle(document.getElementById(`section-${id}`)).display === 'none', sections.Produce);
        assert.equal((await sectionState(page, sections.Bakery)).top, '0px', 'the first visible section has no divider above it');
        assert.equal((await sectionState(page, sections.Dairy)).top, '1px', 'later visible sections keep one divider');
        assert.equal(await surfaceBorder(), '1px');

        await search.fill('Qqqqqq');
        await page.waitForFunction(() => getComputedStyle(document.getElementById('sections-list')).borderTopWidth === '0px');

        await search.fill('');
        await page.waitForFunction(id => getComputedStyle(document.getElementById(`section-${id}`)).display === 'block', sections.Produce);
        assert.equal(await surfaceBorder(), '1px', 'the surface returns when the search is cleared');
        assert.equal((await sectionState(page, sections.Bakery)).top, '1px');

        // Inline styles written without a space also count as hidden.
        await page.evaluate(id => document.getElementById(`section-${id}`).setAttribute('style', 'display:none'), sections.Produce);
        assert.equal((await sectionState(page, sections.Bakery)).top, '0px');
    } finally {
        await browser.close();
    }
});

test('search ignores hidden bought items and finds them once bought items are shown', async () => {
    const browser = await chromium.launch({ headless: true });
    try {
        const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
        const { listID, sections, items } = await openGroupedList(page, 'Search Bought', [
            // More than five items, so the search bar is offered.
            { name: 'Produce', items: [{ name: 'Apples' }, { name: 'Carrots' }, { name: 'Leeks' }, { name: 'Onions' }] },
            { name: 'Bakery', items: [{ name: 'Rye bread' }, { name: 'Quince tart', completed: true }] },
            { name: 'Pantry', items: [{ name: 'Quince jam', completed: true }] }
        ]);
        const app = listComponent(page);
        await app.call('toggleShowCompleted', Number(listID));
        await page.waitForFunction(() => Alpine.$data(document.querySelector('[data-list-id]')).showCompleted === false);

        const search = page.locator('input[x-model="searchQuery"]');
        const noResults = page.locator('p', { hasText: 'No results for "Quince"' });
        const found = page.locator('p', { hasText: 'Found:' });
        const shown = id => page.evaluate(id => getComputedStyle(document.getElementById(`section-${id}`)).display !== 'none', id);

        await search.fill('Quince');
        await page.waitForFunction(() => Alpine.$data(document.querySelector('[data-list-id]')).searchedQuery === 'Quince');
        assert.deepEqual(await app.get('searchResults'), [], 'hidden bought items are not counted as results');
        await noResults.waitFor({ state: 'visible' });
        assert.equal(await found.isVisible(), false, 'no "Found" count for hidden bought items');
        await page.waitForFunction(ids => ids.every(id => getComputedStyle(document.getElementById(`section-${id}`)).display === 'none'), [sections.Produce, sections.Bakery, sections.Pantry]);
        assert.equal(await shown(sections.Bakery), false, 'no bare header for a section whose only match is a hidden bought row');

        // Showing bought items refreshes the active search.
        await app.call('toggleShowCompleted', Number(listID));
        await page.waitForFunction(() => Alpine.$data(document.querySelector('[data-list-id]')).searchResults.length === 2);
        assert.deepEqual([...(await app.get('searchResults'))].sort(), [items['Quince tart'], items['Quince jam']].sort());
        await noResults.waitFor({ state: 'hidden' });
        assert.match(await found.innerText(), /Found:\s*2/);
        await page.waitForFunction(ids => ids.every(id => getComputedStyle(document.getElementById(`section-${id}`)).display === 'block'), [sections.Bakery, sections.Pantry]);
        assert.equal(await shown(sections.Produce), false);
        await page.evaluate(id => {
            const row = document.getElementById(`item-${id}`);
            row.closest('.completed-wrapper').querySelector('button').click();
        }, items['Quince jam']);
        await page.locator(`#item-${items['Quince jam']}`).waitFor({ state: 'visible' });
    } finally {
        await browser.close();
    }
});

test('search reveals matches in collapsed bought footers without changing their saved state', async () => {
    const browser = await chromium.launch({ headless: true });
    try {
        const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
        const { sections, items } = await openGroupedList(page, 'Search Collapsed Bought', [
            // More than five items, so the search bar is offered.
            { name: 'Produce', items: [{ name: 'Apples' }, { name: 'Carrots' }, { name: 'Leeks' }, { name: 'Onions' }] },
            { name: 'Bakery', items: [{ name: 'Rye bread' }, { name: 'Quince tart', completed: true }] },
            { name: 'Pantry', items: [{ name: 'Rice' }, { name: 'Quince jam', completed: true }, { name: 'Oats', completed: true }] }
        ]);
        const app = listComponent(page);
        assert.equal(await app.get('showCompleted'), true);
        const saved = () => page.evaluate(() => localStorage.getItem('completedSections'));
        const savedBefore = await saved();
        const row = name => page.locator(`#item-${items[name]}`);
        const search = page.locator('input[x-model="searchQuery"]');
        const found = page.locator('p', { hasText: 'Found:' });

        // Both bought footers start collapsed.
        assert.equal(await row('Quince tart').isVisible(), false);
        assert.equal(await row('Quince jam').isVisible(), false);

        await search.fill('Quince');
        await page.waitForFunction(() => Alpine.$data(document.querySelector('[data-list-id]')).searchedQuery === 'Quince');
        assert.match(await found.innerText(), /Found:\s*2/);
        await row('Quince tart').waitFor({ state: 'visible' });
        await row('Quince jam').waitFor({ state: 'visible' });
        assert.equal(await row('Oats').isVisible(), false, 'non-matching bought rows stay filtered');
        assert.equal(await row('Rye bread').isVisible(), false);
        assert.equal(await saved(), savedBefore, 'revealing matches does not change the saved footer state');

        // Collapsing a footer the search revealed hides it for this query only.
        const header = name => page.locator(`#section-${sections[name]} .completed-wrapper > button`);
        assert.equal(await header('Bakery').getAttribute('aria-expanded'), 'true');
        await header('Bakery').click();
        await row('Quince tart').waitFor({ state: 'hidden' });
        assert.equal(await header('Bakery').getAttribute('aria-expanded'), 'false');
        assert.equal(await saved(), savedBefore, 'collapsing a revealed footer is not saved');
        await header('Bakery').click();
        await row('Quince tart').waitFor({ state: 'visible' });
        assert.equal(await saved(), savedBefore);

        // A query that no longer matches in a footer collapses it again.
        await search.fill('Rice');
        await page.waitForFunction(() => Alpine.$data(document.querySelector('[data-list-id]')).searchedQuery === 'Rice');
        await row('Quince jam').waitFor({ state: 'hidden' });
        assert.equal(await row('Quince tart').isVisible(), false);
        assert.match(await found.innerText(), /Found:\s*1/);
        await row('Rice').waitFor({ state: 'visible' });

        // Opening a footer the search did not reveal is a real choice and is kept.
        assert.equal(await header('Pantry').getAttribute('aria-expanded'), 'false');
        await header('Pantry').click();
        assert.equal(await header('Pantry').getAttribute('aria-expanded'), 'true');
        assert.equal(await row('Oats').isVisible(), false, 'non-matching bought rows stay filtered in an opened footer');

        // Closing a saved-open footer during a search and then opening it
        // again leaves it saved open.
        const pantryOpen = async () => JSON.parse(await saved() || '{}')[`section-${sections.Pantry}`];
        await search.fill('Quince');
        await page.waitForFunction(() => Alpine.$data(document.querySelector('[data-list-id]')).searchedQuery === 'Quince');
        await row('Quince jam').waitFor({ state: 'visible' });
        await header('Pantry').click();
        await row('Quince jam').waitFor({ state: 'hidden' });
        assert.equal(await pantryOpen(), false);
        await header('Pantry').click();
        await row('Quince jam').waitFor({ state: 'visible' });
        assert.equal(await pantryOpen(), true, "the user's last action, opening, is saved");

        // Clearing the search restores each footer's own state.
        await search.fill('');
        await row('Oats').waitFor({ state: 'visible' });
        await row('Quince jam').waitFor({ state: 'visible' });
        await row('Quince tart').waitFor({ state: 'hidden' });
        const state = JSON.parse(await saved() || '{}');
        assert.equal(state[`section-${sections.Pantry}`], true);
        assert.ok(!state[`section-${sections.Bakery}`], 'the revealed footer was never saved as open');

        // The restored state survives a reload.
        await reloadList(page);
        await row('Oats').waitFor({ state: 'visible' });
        assert.equal(await row('Quince tart').isVisible(), false);
    } finally {
        await browser.close();
    }
});

test('a search match ticked into an empty bought footer stays visible and counted', async () => {
    const browser = await chromium.launch({ headless: true });
    try {
        const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
        const { items } = await openGroupedList(page, 'Search Tick Into Footer', [
            // More than five items, so the search bar is offered.
            { name: 'Produce', items: [{ name: 'Apples' }, { name: 'Carrots' }, { name: 'Leeks' }, { name: 'Quince fresh' }] },
            { name: 'Bakery', items: [{ name: 'Rye bread' }, { name: 'Quince tart' }] }
        ]);
        const app = listComponent(page);
        assert.equal(await app.get('showCompleted'), true);
        const row = name => page.locator(`#item-${items[name]}`);
        const inFooter = name => page.evaluate(id => !!document.getElementById(`item-${id}`).closest('.completed-items'), items[name]);
        const found = page.locator('p', { hasText: 'Found:' });

        await page.locator('input[x-model="searchQuery"]').fill('Quince');
        await page.waitForFunction(() => Alpine.$data(document.querySelector('[data-list-id]')).searchedQuery === 'Quince');
        assert.match(await found.innerText(), /Found:\s*2/);

        // Ticked here: the row moves into its section's collapsed footer.
        await page.locator(`#item-${items['Quince fresh']} button[role="checkbox"]`).click();
        await page.waitForFunction(id => !!document.getElementById(`item-${id}`).closest('.completed-items'), items['Quince fresh']);
        await row('Quince fresh').waitFor({ state: 'visible' });
        assert.match(await found.innerText(), /Found:\s*2/);

        // Ticked on another device; the change arrives in realtime.
        assert.equal((await page.request.post(`${baseURL}/items/${items['Quince tart']}/toggle`, { form: { completed: 'true' } })).status(), 200);
        await page.waitForFunction(id => !!document.getElementById(`item-${id}`)?.closest('.completed-items'), items['Quince tart']);
        await row('Quince tart').waitFor({ state: 'visible' });
        assert.equal(await inFooter('Quince tart'), true);
        assert.match(await found.innerText(), /Found:\s*2/);
        assert.equal(await row('Rye bread').isVisible(), false);
    } finally {
        await browser.close();
    }
});

// Opens a list with bought items hidden and searches it, returning helpers
// for the search status lines.
async function searchWithBoughtHidden(page, prefix, spec, query) {
    const opened = await openGroupedList(page, prefix, spec);
    const app = listComponent(page);
    await app.call('toggleShowCompleted', Number(opened.listID));
    await page.waitForFunction(() => Alpine.$data(document.querySelector('[data-list-id]')).showCompleted === false);
    await page.locator('input[x-model="searchQuery"]').fill(query);
    await page.waitForFunction(query => Alpine.$data(document.querySelector('[data-list-id]')).searchedQuery === query, query);
    return {
        ...opened,
        app,
        found: page.locator('p', { hasText: 'Found:' }),
        noResults: page.locator('p', { hasText: `No results for "${query}"` }),
        shown: id => page.evaluate(id => getComputedStyle(document.getElementById(`section-${id}`)).display !== 'none', id)
    };
}

test('an active search picks up a bought match that another device unticks', async () => {
    const browser = await chromium.launch({ headless: true });
    try {
        const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
        const { sections, items, app, found, noResults, shown } = await searchWithBoughtHidden(page, 'Search Remote Untick', [
            // More than five items, so the search bar is offered.
            { name: 'Produce', items: [{ name: 'Apples' }, { name: 'Carrots' }, { name: 'Leeks' }, { name: 'Onions' }] },
            { name: 'Bakery', items: [{ name: 'Bagel' }, { name: 'Quince tart', completed: true }] }
        ], 'Quince');
        await noResults.waitFor({ state: 'visible' });

        // Another device unticks the bought match; the change arrives in realtime.
        assert.equal((await page.request.post(`${baseURL}/items/${items['Quince tart']}/toggle`, { form: { completed: 'false' } })).status(), 200);
        await page.locator(`#item-${items['Quince tart']}`).waitFor({ state: 'visible' });
        assert.deepEqual(await app.get('searchResults'), [items['Quince tart']]);
        assert.match(await found.innerText(), /Found:\s*1/);
        assert.equal(await noResults.isVisible(), false);
        assert.equal(await shown(sections.Bakery), true);
        assert.equal(await shown(sections.Produce), false);
        assert.equal(await page.locator(`#item-${items.Bagel}`).isVisible(), false, 'non-matching rows stay filtered');
    } finally {
        await browser.close();
    }
});

test('ticking the only search match while bought items are hidden leaves no stale result', async () => {
    const browser = await chromium.launch({ headless: true });
    try {
        const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
        const { sections, items, app, found, noResults, shown } = await searchWithBoughtHidden(page, 'Search Local Tick', [
            // More than five items, so the search bar is offered.
            { name: 'Produce', items: [{ name: 'Apples' }, { name: 'Carrots' }, { name: 'Leeks' }, { name: 'Onions' }] },
            { name: 'Pantry', items: [{ name: 'Quince jam' }, { name: 'Rice' }] }
        ], 'Quince');
        assert.match(await found.innerText(), /Found:\s*1/);
        assert.equal(await shown(sections.Pantry), true);

        await page.locator(`#item-${items['Quince jam']} button[role="checkbox"]`).click();
        await page.waitForFunction(() => Alpine.$data(document.querySelector('[data-list-id]')).searchResults.length === 0);
        await noResults.waitFor({ state: 'visible' });
        assert.equal(await found.isVisible(), false, 'no count pointing at a hidden row');
        await page.waitForFunction(id => getComputedStyle(document.getElementById(`section-${id}`)).display === 'none', sections.Pantry);
        assert.equal(await shown(sections.Produce), false);
        assert.equal(await page.locator(`#item-${items.Rice}`).isVisible(), false);
        assert.equal(await app.get('searchedQuery'), 'Quince');
    } finally {
        await browser.close();
    }
});

test('the last visible row keeps inside the rounded bottom of the list surface', async () => {
    const browser = await chromium.launch({ headless: true });
    try {
        const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
        const { sections, items } = await openGroupedList(page, 'Rounded End', [
            { name: 'Produce', items: [{ name: 'Apples' }, { name: 'Carrots' }, { name: 'Leeks' }, { name: 'Bananas', completed: true }] },
            { name: 'Dairy', items: [{ name: 'Milk' }, { name: 'Cheese', uncertain: true }] }
        ]);
        const radius = id => page.evaluate(id => {
            const el = document.getElementById(id) || document.querySelector(id);
            const style = getComputedStyle(el);
            return [style.borderBottomLeftRadius, style.borderBottomRightRadius].join(' ');
        }, id);
        const surfaceRadius = await page.locator('#sections-list').evaluate(el => parseFloat(getComputedStyle(el).borderBottomLeftRadius));
        const inner = `${surfaceRadius - 1}px ${surfaceRadius - 1}px`;

        assert.equal(await radius(`item-${items.Cheese}`), inner, 'an uncertain last row is rounded');
        assert.equal(await radius(`item-${items.Milk}`), '0px 0px');

        // Last section ending with a closed bought footer.
        await page.request.post(`${baseURL}/items/${items.Milk}/toggle`, { form: { completed: 'true' } });
        await page.request.post(`${baseURL}/items/${items.Cheese}/toggle`, { form: { completed: 'true' } });
        await reloadList(page);
        const footer = `#section-${sections.Dairy} .completed-wrapper`;
        assert.equal(await radius(footer), inner);
        assert.equal(await radius(`${footer} > button`), inner);
        assert.equal(await radius(`#section-${sections.Produce} .completed-wrapper`), '0px 0px', 'only the last section is rounded');

        // Opened: the last bought row is the last thing painted.
        await page.locator(`${footer} > button`).click();
        await page.waitForFunction(selector => getComputedStyle(document.querySelector(selector)).display !== 'none', `${footer} .completed-items`);
        const lastBought = await page.locator(`${footer} .completed-items > [data-item-id]`).last().getAttribute('id');
        assert.equal(await radius(lastBought), inner);
        assert.equal(await radius(`${footer} > button`), '0px 0px');

        // Filtering away the last section moves the rounding to the new last row.
        await page.locator('input[x-model="searchQuery"]').fill('Apples');
        await page.waitForFunction(id => getComputedStyle(document.getElementById(`section-${id}`)).display === 'none', sections.Dairy);
        assert.equal(await radius(`#section-${sections.Produce} .completed-wrapper`), inner);
    } finally {
        await browser.close();
    }
});

test('dark mode separates sections with a stronger divider than item rows', async () => {
    const browser = await chromium.launch({ headless: true });
    try {
        const page = await browser.newPage({ viewport: { width: 390, height: 844 }, colorScheme: 'dark' });
        const { sections } = await openGroupedList(page, 'Dark Sections', [
            { name: 'Produce', items: [{ name: 'Apples' }, { name: 'Bananas' }] },
            { name: 'Dairy', items: [{ name: 'Milk' }] }
        ]);
        assert.ok(await page.evaluate(() => document.documentElement.classList.contains('dark')));
        const colors = await page.evaluate(ids => ({
            section: getComputedStyle(document.getElementById(`section-${ids.Dairy}`)).borderTopColor,
            item: getComputedStyle(document.querySelector(`#section-${ids.Produce} .active-items > .shopping-item + .shopping-item`)).borderTopColor,
            surface: getComputedStyle(document.getElementById('sections-list')).backgroundColor
        }), sections);
        assert.notEqual(colors.section, colors.item, 'section and item dividers differ');
        assert.notEqual(colors.section, colors.surface);
    } finally {
        await browser.close();
    }
});

test('drag drop targets sit inside the list surface as separate rounded zones', async () => {
    const browser = await chromium.launch({ headless: true });
    try {
        for (const viewport of [{ width: 1280, height: 900 }, { width: 390, height: 844 }]) {
            const page = await browser.newPage({ viewport });
            const { listID, sections } = await openGroupedList(page, 'Drop Targets', [
                { name: 'Produce', items: [{ name: 'Apples' }] },
                { name: 'Bakery', items: [{ name: 'Bread', completed: true }] },
                { name: 'Spare A' },
                { name: 'Spare B' }
            ]);
            await page.request.post(`${baseURL}/lists/${listID}/toggle-completed`);
            await reloadList(page);
            const app = listComponent(page);
            await app.call('showEmptyDropTargets');

            const geometry = await page.evaluate(() => {
                const list = document.getElementById('sections-list').getBoundingClientRect();
                return {
                    list: { left: list.left, right: list.right, top: list.top, bottom: list.bottom },
                    targets: Array.from(document.querySelectorAll('#sections-list > .drag-drop-target')).map(el => {
                        const box = el.getBoundingClientRect();
                        return { id: el.dataset.sectionId, left: box.left, right: box.right, top: box.top, bottom: box.bottom, radius: parseFloat(getComputedStyle(el).borderTopLeftRadius), display: getComputedStyle(el).display };
                    })
                };
            });
            const label = `${viewport.width}px`;
            const ids = geometry.targets.map(target => target.id);
            for (const id of [sections.Bakery, sections['Spare A'], sections['Spare B']]) {
                assert.ok(ids.includes(id), `${label}: hidden section ${id} becomes a drop target`);
            }
            geometry.targets.forEach((target, index) => {
                assert.equal(target.display, 'block');
                assert.ok(target.left >= geometry.list.left + 4 && target.right <= geometry.list.right - 4, `${label}: target inset from the surface sides`);
                assert.ok(target.top > geometry.list.top && target.bottom <= geometry.list.bottom - 4, `${label}: target inside the surface`);
                assert.ok(target.radius > 0, `${label}: target has rounded corners`);
                if (index > 0) assert.ok(target.top - geometry.targets[index - 1].bottom >= 4, `${label}: targets do not share a seam`);
            });

            await app.call('hideEmptyDropTargets');
            assert.equal(await page.locator('#sections-list > .drag-drop-target').count(), 0);
            assert.equal((await sectionState(page, sections.Bakery)).display, 'none', `${label}: the fully bought section is hidden again`);
            assert.equal((await sectionState(page, sections['Spare A'])).display, 'none');
            assert.equal((await sectionState(page, sections.Produce)).display, 'block');
            await page.close();
        }
    } finally {
        await browser.close();
    }
});

test('phone layouts keep the last row reachable above the bottom bar inside safe areas', async () => {
    const browser = await chromium.launch({ headless: true });
    try {
        const setup = await browser.newPage({ viewport: { width: 1280, height: 900 } });
        const items = Array.from({ length: 12 }, (_, i) => ({ name: `Row ${i + 1}` }));
        await openGroupedList(setup, 'Viewport Space', [{ name: 'Produce', items }]);
        const listURL = setup.url();
        await setup.close();

        // A small phone in the browser, and a notched phone as an installed
        // app (status bar and home indicator as safe-area insets).
        const phones = [
            { label: 'small phone', width: 375, height: 667, insets: null },
            { label: 'notched phone', width: 430, height: 932, insets: { top: 59, bottom: 34, left: 0, right: 0 } }
        ];
        for (const phone of phones) {
            const context = await browser.newContext({ viewport: { width: phone.width, height: phone.height }, isMobile: true, hasTouch: true });
            const page = await context.newPage();
            if (phone.insets) {
                const cdp = await context.newCDPSession(page);
                await cdp.send('Emulation.setSafeAreaInsetsOverride', { insets: phone.insets });
            }
            await page.goto(listURL, { waitUntil: 'networkidle' });
            await page.locator('#sections-list .shopping-item').first().waitFor({ state: 'visible' });

            const top = await page.evaluate(() => ({
                headerTop: document.querySelector('header').getBoundingClientRect().top,
                logoTop: document.querySelector('header .app-logo-header').getBoundingClientRect().top
            }));
            const insetTop = phone.insets?.top || 0;
            assert.ok(top.logoTop >= insetTop, `${phone.label}: the header clears the status bar (${top.logoTop}px)`);
            assert.ok(top.logoTop - insetTop <= 16, `${phone.label}: no stacked spacing above the header (${top.logoTop - insetTop}px)`);

            await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
            const bottom = await page.evaluate(() => {
                const rows = Array.from(document.querySelectorAll('#sections-list .shopping-item'));
                const last = rows[rows.length - 1].getBoundingClientRect();
                const bar = document.getElementById('mobile-add-item-btn').closest('.fixed').getBoundingClientRect();
                // The page reserves --mobile-bottom-bar-height for the bar;
                // resolve it to pixels to catch drift from the real bar.
                const probe = document.createElement('div');
                probe.style.height = 'var(--mobile-bottom-bar-height)';
                document.body.appendChild(probe);
                const reserved = probe.getBoundingClientRect().height;
                probe.remove();
                return {
                    barHeight: bar.height,
                    reserved,
                    lastBottom: last.bottom,
                    barTop: bar.top,
                    barBottom: bar.bottom,
                    viewport: window.innerHeight,
                    overflow: document.documentElement.scrollWidth > document.documentElement.clientWidth
                };
            });
            const insetBottom = phone.insets?.bottom || 0;
            assert.equal(bottom.overflow, false, `${phone.label}: no horizontal scrolling`);
            assert.ok(Math.abs(bottom.barHeight - bottom.reserved) < 1, `${phone.label}: --mobile-bottom-bar-height (${bottom.reserved}px) matches the bar (${bottom.barHeight}px)`);
            assert.ok(bottom.lastBottom <= bottom.barTop, `${phone.label}: the last row scrolls fully above the bottom bar (${bottom.lastBottom} > ${bottom.barTop})`);
            assert.ok(bottom.barTop - bottom.lastBottom <= 24, `${phone.label}: no wasted space between the last row and the bar (${bottom.barTop - bottom.lastBottom}px)`);
            assert.ok(bottom.viewport - bottom.barBottom >= insetBottom, `${phone.label}: the bar stays above the home indicator`);
            assert.ok(bottom.viewport - bottom.barBottom <= Math.max(insetBottom, 16), `${phone.label}: the bar sits close to the bottom edge (${bottom.viewport - bottom.barBottom}px)`);
            await context.close();
        }
    } finally {
        await browser.close();
    }
});

test('Settings identifies Cartography and displays the running build identity', async () => {
    const browser = await chromium.launch({ headless: true });
    try {
        const page = await browser.newPage({ viewport: { width: 390, height: 844 }, isMobile: true });
        await page.goto(baseURL, { waitUntil: 'networkidle' });

        const version = await page.evaluate(async () => {
            const response = await fetch('/api/version');
            if (!response.ok) throw new Error('Version endpoint returned ' + response.status);
            return response.json();
        });

        await page.locator('header button').last().click();
        const settings = page.locator('[x-data*="currentVersion"]').first();
        await settings.waitFor({ state: 'visible' });
        const content = await settings.innerText();

        assert.match(content, new RegExp('Cartography\\s+' + version.current));
        assert.ok(content.includes('Build ' + version.short_commit), 'Settings should show the short running commit SHA');
        assert.ok(!content.includes('Koffan'), 'Settings version area should not use the inherited Koffan identity');
        assert.equal(await settings.locator('a[href="https://github.com/jimboradley/Cartography/issues"]').count(), 1, 'Settings bug reports should go to Cartography');
    } finally {
        await browser.close();
    }
});


test('list Settings identifies Cartography and displays the running build identity', async () => {
    const browser = await chromium.launch({ headless: true });
    try {
        const page = await browser.newPage({ viewport: { width: 390, height: 844 }, isMobile: true });
        const name = uniqueListName('Build Identity');
        const row = await createList(page, name);
        await row.locator('a[href^="/lists/"]').filter({ hasText: name }).click();
        await page.waitForURL(/\\/lists\\/\\d+/);

        const version = await page.evaluate(async () => {
            const response = await fetch('/api/version');
            if (!response.ok) throw new Error('Version endpoint returned ' + response.status);
            return response.json();
        });

        await page.locator('header button').evaluateAll(buttons => {
            const settingsButton = buttons.find(button => button.getAttribute('@click') === 'showSettings = true');
            if (!settingsButton) throw new Error('Could not find the list Settings button');
            settingsButton.click();
        });
        const settings = page.locator('[x-data*="currentVersion"]').first();
        await settings.waitFor({ state: 'visible' });
        const content = await settings.innerText();

        assert.match(content, new RegExp('Cartography\\\\s+' + version.current));
        assert.ok(content.includes('Build ' + version.short_commit), 'List Settings should show the short running commit SHA');
        assert.ok(!content.includes('Koffan'), 'List Settings version area should not use the inherited Koffan identity');
        assert.equal(await settings.locator('a[href="https://github.com/jimboradley/Cartography/issues"]').count(), 1, 'List Settings bug reports should go to Cartography');
    } finally {
        await browser.close();
    }
});
