const assert = require('node:assert/strict');
const test = require('node:test');
const { chromium } = require('playwright');

const baseURL = process.env.BASE_URL || 'http://127.0.0.1:8080';
const layoutViewportHeight = 900;
const visibleViewportHeight = 844;

// Headless Chromium has no collapsing browser chrome, so its visual viewport
// always matches the 900px layout viewport. A mobile browser with its address
// bar showing reports a smaller visualViewport.height (and fires
// visualViewport "resize" when it changes) while 100vh stays at the layout
// height. Emulate that through the same path real browsers use: patch the
// visualViewport.height getter before any page script runs, in every document
// this page loads, and let static/viewport.js publish the value itself.
async function installVisibleViewportControl(page) {
    await page.addInitScript(() => {
        const proto = Object.getPrototypeOf(window.visualViewport);
        const native = Object.getOwnPropertyDescriptor(proto, 'height');
        Object.defineProperty(proto, 'height', {
            configurable: true,
            enumerable: native.enumerable,
            get() {
                const emulated = window.__emulatedVisibleViewportHeight;
                return typeof emulated === 'number' ? emulated : native.get.call(this);
            }
        });
    });
}

// Show the emulated browser chrome in the current document: shrink the visible
// viewport and fire the visualViewport resize event a real browser would fire.
async function showBrowserChrome(page) {
    const before = await page.evaluate(() => ({
        visible: window.visualViewport.height,
        published: getComputedStyle(document.documentElement).getPropertyValue('--app-viewport-height').trim()
    }));
    assert.deepEqual(
        before,
        { visible: layoutViewportHeight, published: `${layoutViewportHeight}px` },
        'before the chrome appears, the visible viewport should match the layout viewport'
    );

    await page.evaluate(height => {
        window.__emulatedVisibleViewportHeight = height;
        window.visualViewport.dispatchEvent(new Event('resize'));
    }, visibleViewportHeight);
}

// The page may be no taller than its content needs or the visible viewport,
// whichever is larger. A 100vh/100dvh shell stays at the 900px layout height
// and adds phantom scroll whenever its content is shorter than that.
async function assertPageDoesNotScroll(page, label, { requireShort }) {
    const metrics = await page.evaluate(() => {
        const root = document.documentElement;
        const shell = document.querySelector('.app-shell');
        // Height the shell's content actually needs, ignoring its viewport
        // min-height.
        const previousMinHeight = shell.style.minHeight;
        shell.style.minHeight = '0px';
        const content = shell.getBoundingClientRect().height;
        shell.style.minHeight = previousMinHeight;
        return {
            visible: window.visualViewport.height,
            published: parseFloat(getComputedStyle(root).getPropertyValue('--app-viewport-height')),
            layout: root.clientHeight,
            content,
            document: root.scrollHeight,
            body: document.body.getBoundingClientRect().height,
            shell: shell.getBoundingClientRect().height
        };
    });
    const details = `${label}: ${JSON.stringify(metrics)}`;
    const expected = Math.max(metrics.visible, metrics.content);

    assert.equal(metrics.layout, layoutViewportHeight, `layout viewport should stay at 100vh; ${details}`);
    assert.equal(metrics.visible, visibleViewportHeight, `visible viewport emulation should be active; ${details}`);
    assert.equal(metrics.published, visibleViewportHeight, `viewport.js should publish the visible height; ${details}`);
    if (requireShort) {
        assert.ok(metrics.content < visibleViewportHeight, `${label} should be short enough to fit; ${details}`);
    }
    assert.ok(
        metrics.shell <= expected + 1 && metrics.body <= expected + 1,
        `${label} should not be taller than its content or the visible viewport; ${details}`
    );
    assert.ok(
        metrics.document <= Math.max(metrics.layout, expected) + 1,
        `${label} document should not overflow beyond its content; ${details}`
    );
}

// Negative control: prove this fixture would expose the original 100vh bug.
// Forcing the old sizing rule on the short empty-list page must make the shell
// taller than the emulated visible viewport, even though the layout viewport
// remains 900px. This guards against silently losing the visual-viewport
// emulation and having the regression test pass without exercising the bug.
async function assertLegacyViewportWouldOverflow(page) {
    const legacyHeight = await page.evaluate(() => {
        const shell = document.querySelector('.app-shell');
        const previousMinHeight = shell.style.minHeight;
        shell.style.minHeight = '100vh';
        const height = shell.getBoundingClientRect().height;
        shell.style.minHeight = previousMinHeight;
        return height;
    });
    assert.ok(
        legacyHeight > visibleViewportHeight + 1,
        `legacy 100vh sizing should recreate the phantom overflow: shell=${legacyHeight}px, visible=${visibleViewportHeight}px`
    );
}

test('short home and empty-list pages do not gain phantom vertical scroll when browser chrome is visible', async () => {
    const browser = await chromium.launch({ headless: true });
    try {
        const page = await browser.newPage({
            viewport: { width: 390, height: layoutViewportHeight },
            isMobile: true
        });
        await installVisibleViewportControl(page);

        await page.goto(baseURL, { waitUntil: 'networkidle' });
        await page.waitForFunction(() => {
            const app = document.querySelector('[x-data="homePage()"]');
            return app && (Alpine.$data(app)._crudReady || Alpine.$data(app)._crudShown);
        });
        await showBrowserChrome(page);
        // Other browser tests may add lists to this server concurrently, so the home
        // page is only as short as the shared database allows.
        await assertPageDoesNotScroll(page, 'home page', { requireShort: false });

        const name = `Viewport ${process.pid} ${Date.now()}`;
        await page.locator('[data-testid="create-list-button"]:visible').first().click();
        const modal = page.locator('.fixed.inset-0').filter({ has: page.locator('form') }).first();
        await modal.locator('input[type="text"]').fill(name);
        await modal.locator('form button[type="submit"]').click();
        await modal.waitFor({ state: 'hidden' });

        const row = page.locator('#lists-container [id^="home-list-"]').filter({ hasText: name }).first();
        await row.waitFor({ state: 'visible' });
        // Opening the list is a full document navigation: the new document gets
        // a fresh viewport.js and the init script above, but no emulated chrome
        // until showBrowserChrome runs again.
        await row.locator('a[href^="/lists/"]').first().click();
        await page.waitForURL(url => url.pathname.startsWith('/lists/') && url.pathname.slice(7).length > 0);
        await page.waitForFunction(() => {
            const app = document.querySelector('[data-list-id]');
            return app && (Alpine.$data(app)._crudReady || Alpine.$data(app)._crudShown);
        });
        assert.equal(await page.locator('.shopping-item').count(), 0, 'new list should be empty');
        await showBrowserChrome(page);
        await assertPageDoesNotScroll(page, 'empty list page', { requireShort: true });
        await assertLegacyViewportWouldOverflow(page);
    } finally {
        await browser.close();
    }
});


test('mobile add keeps Add visible above the keyboard and Enter adds without closing the form', async () => {
    const browser = await chromium.launch({ headless: true });
    try {
        const page = await browser.newPage({
            viewport: { width: 390, height: layoutViewportHeight },
            isMobile: true
        });
        await installVisibleViewportControl(page);

        await page.goto(baseURL, { waitUntil: 'networkidle' });
        await page.waitForFunction(() => {
            const app = document.querySelector('[x-data="homePage()"]');
            return app && (Alpine.$data(app)._crudReady || Alpine.$data(app)._crudShown);
        });

        const listName = `Keyboard flow ${process.pid} ${Date.now()}`;
        await page.locator('[data-testid="create-list-button"]:visible').first().click();
        const createModal = page.locator('.fixed.inset-0').filter({ has: page.locator('form') }).first();
        await createModal.locator('input[type="text"]').fill(listName);
        await createModal.locator('form button[type="submit"]').click();
        await createModal.waitFor({ state: 'hidden' });
        const listRow = page.locator('#lists-container [id^="home-list-"]').filter({ hasText: listName }).first();
        await listRow.waitFor({ state: 'visible' });
        await listRow.locator('a[href^="/lists/"]').first().click();
        await page.waitForURL(url => url.pathname.startsWith('/lists/') && url.pathname.slice(7).length > 0);
        await page.waitForFunction(() => {
            const app = document.querySelector('[data-list-id]');
            return app && (Alpine.$data(app)._crudReady || Alpine.$data(app)._crudShown);
        });

        await page.locator('#mobile-add-item-btn').click();
        const modal = page.locator('.mobile-add-overlay');
        await modal.waitFor({ state: 'visible' });

        // Emulate the visual viewport resize caused by the Android software keyboard.
        const keyboardHeight = 390;
        await page.evaluate(height => {
            window.__emulatedVisibleViewportHeight = height;
            window.visualViewport.dispatchEvent(new Event('resize'));
        }, keyboardHeight);
        await page.waitForFunction(height =>
            Math.abs(parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--app-viewport-height')) - height) < 1,
        keyboardHeight);

        const addAction = modal.locator('.mobile-add-actions');
        const bounds = await addAction.boundingBox();
        assert.ok(bounds, 'mobile Add action should have a layout box');
        assert.ok(bounds.y + bounds.height <= keyboardHeight + 1,
            `Add action should remain above the keyboard: ${JSON.stringify(bounds)}`);

        const name = `Keyboard item ${process.pid} ${Date.now()}`;
        const input = modal.locator('input[name="name"]');
        await input.fill(name);
        await input.press('Enter');

        await page.waitForFunction(value =>
            Array.from(document.querySelectorAll('.shopping-item')).some(item =>
                item.textContent.includes(value)
            ), name);
        // The optimistic CRUD render can expose the new row before the async
        // submit handler reaches its form-reset step. Wait for that completion
        // instead of asserting against an intermediate UI state.
        await page.waitForFunction(() => {
            const field = document.querySelector('.mobile-add-overlay input[name="name"]');
            return field && field.value === '' && document.activeElement === field;
        });
        assert.equal(await modal.isVisible(), true, 'the add form should remain open for the next item');
        assert.equal(await input.inputValue(), '', 'successful Enter submission should clear the name');
        assert.equal(await input.evaluate(element => document.activeElement === element), true,
            'the name field should stay focused for rapid consecutive additions');
    } finally {
        await browser.close();
    }
});
