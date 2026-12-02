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

test('list setup cannot be dismissed while submission is in progress', async () => {
    const browser = await chromium.launch({ headless: true });
    let releaseSubmission;
    try {
        const page = await browser.newPage({ viewport: { width: 390, height: 844 }, isMobile: true });
        const name = uniqueListName('Protected Setup');
        await page.goto(baseURL, { waitUntil: 'networkidle' });
        await page.locator('[data-testid="create-list-button"]:visible').first().click();

        const modal = page.locator('.fixed.inset-0').filter({ has: page.locator('form') }).first();
        await modal.locator('[data-list-type="hardware"]').click();
        await modal.locator('input[type="text"]').fill(name);
        let markSubmissionStarted;
        const submissionStarted = new Promise(resolve => { markSubmissionStarted = resolve; });
        const submissionGate = new Promise(resolve => { releaseSubmission = resolve; });
        await page.route('**/lists', async route => {
            if (route.request().method() === 'POST') {
                markSubmissionStarted();
                await submissionGate;
            }
            await route.continue();
        });
        await page.evaluate(() => {
            Object.defineProperty(navigator, 'onLine', { configurable: true, value: true });
            const component = Alpine.$data(document.querySelector('[x-data="homePage()"]'));
            const submitList = component.submitList.bind(component);
            component.submitList = function () {
                // Keep this test on the online request path even if background
                // connectivity events update the component after page startup.
                this.isOnline = true;
                return submitList();
            };
        });
        assert.equal(await page.evaluate(() => {
            const component = Alpine.$data(document.querySelector('[x-data="homePage()"]'));
            return navigator.onLine && component.isOnline;
        }), true, 'the browser and home-page component must be online before submission');

        await modal.locator('form button[type="submit"]').click();
        await Promise.race([
            submissionStarted,
            new Promise((_, reject) => setTimeout(() => reject(new Error('Timed out waiting for list POST request')), 10000))
        ]);
        await modal.getByRole('button', { name: /cancel/i }).evaluate(button => button.click());
        assert.equal(await page.evaluate(() => {
            const component = Alpine.$data(document.querySelector('[x-data="homePage()"]'));
            return component.showNewListModal;
        }), true, 'the cancel action must not close the modal during submission');
        releaseSubmission();
        await modal.waitFor({ state: 'visible' });
        assert.equal(await modal.locator('input[data-section-name]:checked').count(), 10);

        await modal.waitFor({ state: 'hidden' });
        const row = page.locator('#lists-container [id^="home-list-"]').filter({ hasText: name }).first();
        await row.waitFor({ state: 'visible' });
        await row.locator('a[href^="/lists/"]').filter({ hasText: name }).click();
        await page.waitForURL(/\/lists\/\d+/);
        const sectionNames = await getUniqueSectionNames(page);
        assert.equal(sectionNames.length, 10, 'the selected hardware preset sections should be created despite the attempted dismissal');
    } finally {
        releaseSubmission?.();
        await browser.close();
    }
});

test('abandoning a failed list setup does not reuse its partially created list', async () => {
    const browser = await chromium.launch({ headless: true });
    try {
        const page = await browser.newPage({ viewport: { width: 390, height: 844 }, isMobile: true });
        const abandonedName = uniqueListName('Abandoned Setup');
        const replacementName = uniqueListName('Replacement Setup');
        await page.goto(baseURL, { waitUntil: 'networkidle' });
        await page.locator('[data-testid="create-list-button"]:visible').first().click();

        const modal = page.locator('.fixed.inset-0').filter({ has: page.locator('form') }).first();
        await modal.locator('[data-list-type="hardware"]').click();
        await modal.locator('input[type="text"]').fill(abandonedName);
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
        await modal.getByRole('button', { name: /cancel/i }).click();
        await modal.waitFor({ state: 'hidden' });

        await page.locator('[data-testid="create-list-button"]:visible').first().click();
        const replacementModal = page.locator('.fixed.inset-0').filter({ has: page.locator('form') }).first();
        await replacementModal.locator('[data-list-type="hardware"]').click();
        await replacementModal.locator('input[type="text"]').fill(replacementName);

        await page.evaluate(() => {
            const component = Alpine.$data(document.querySelector('[x-data="homePage()"]'));
            component.crudBatch = component.__testOriginalCrudBatch;
            delete component.__testOriginalCrudBatch;
        });
        await replacementModal.locator('form button[type="submit"]').click();
        await replacementModal.waitFor({ state: 'hidden' });

        const abandonedRow = page.locator('#lists-container [id^="home-list-"]').filter({ hasText: abandonedName });
        const replacementRow = page.locator('#lists-container [id^="home-list-"]').filter({ hasText: replacementName });
        await replacementRow.waitFor({ state: 'visible' });
        await page.waitForFunction(name => !Array.from(document.querySelectorAll('#lists-container [id^="home-list-"]'))
            .some(row => row.textContent.includes(name)), abandonedName);
        assert.equal(await abandonedRow.count(), 0, 'canceling a failed setup should remove its partially created list');

        await replacementRow.locator('a[href^="/lists/"]').filter({ hasText: replacementName }).click();
        await page.waitForURL(/\/lists\/\d+/);
        const replacementSections = await getUniqueSectionNames(page);
        assert.equal(replacementSections.length, 10, 'the replacement list should receive its own selected sections');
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
        const bounds = await modalPanel.boundingBox();
        assert.ok(bounds && bounds.height <= 560, 'the setup panel should fit within a short phone viewport');
        assert.ok(await modalPanel.evaluate(element => element.scrollHeight > element.clientHeight));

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
        assert.equal(await page.locator('#sections-list [data-section-id]').count(), 0);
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
