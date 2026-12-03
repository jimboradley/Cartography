const assert = require('node:assert/strict');
const test = require('node:test');
const { chromium } = require('playwright');

const baseURL = process.env.BASE_URL || 'http://127.0.0.1:8080';
const layoutViewportHeight = 900;
const visualViewportHeight = 844;

async function emulateCollapsedBrowserChrome(page) {
    await page.addStyleTag({
        content: `:root { --app-viewport-height: ${visualViewportHeight}px !important; }`
    });
}

async function assertPageDoesNotScroll(page, label) {
    const metrics = await page.evaluate(() => ({
        visualViewport: parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--app-viewport-height')),
        layoutViewport: document.documentElement.clientHeight,
        document: document.documentElement.scrollHeight,
        body: document.body.scrollHeight,
        page: document.querySelector('.page-viewport')?.getBoundingClientRect().height
    }));
    assert.ok(
        metrics.visualViewport === visualViewportHeight,
        `visual viewport emulation should be active: ${JSON.stringify(metrics)}`
    );
    assert.ok(
        metrics.layoutViewport === layoutViewportHeight &&
        metrics.document <= metrics.layoutViewport + 1 &&
        metrics.body <= metrics.visualViewport + 1 &&
        metrics.page <= metrics.visualViewport + 1,
        `${label} should not scroll within the visible viewport: ${JSON.stringify(metrics)}`
    );
}

test('short home and empty-list pages do not gain phantom vertical scroll when browser chrome is visible', async () => {
    const browser = await chromium.launch({ headless: true });
    try {
        const page = await browser.newPage({
            viewport: { width: 390, height: layoutViewportHeight },
            isMobile: true
        });
        await page.goto(baseURL, { waitUntil: 'networkidle' });
        await page.waitForFunction(() => {
            const app = document.querySelector('[x-data="homePage()"]');
            return app && (Alpine.$data(app)._crudReady || Alpine.$data(app)._crudShown);
        });

        // Headless Chromium has no collapsing browser chrome. Keep its layout
        // viewport at 900px, but emulate the 844px dynamic viewport exposed by
        // a mobile browser while its address bar is visible. On the old
        // min-h-screen implementation, 100vh remains 900px and this test fails.
        await emulateCollapsedBrowserChrome(page);
        await assertPageDoesNotScroll(page, 'home page');

        await page.locator('[data-testid="create-list-button"]:visible').first().click();
        const modal = page.locator('.fixed.inset-0').filter({ has: page.locator('form') }).first();
        await modal.locator('input[type="text"]').fill(`Viewport ${process.pid} ${Date.now()}`);
        await modal.locator('form button[type="submit"]').click();
        await modal.waitFor({ state: 'hidden' });

        const row = page.locator('#lists-container [id^="home-list-"]').first();
        await row.waitFor({ state: 'visible' });
        await row.locator('a[href^="/lists/"]').first().click();
        await page.waitForURL(url => url.pathname.startsWith('/lists/') && url.pathname.slice(7).length > 0);
        await page.waitForFunction(() => {
            const app = document.querySelector('[data-list-id]');
            return app && (Alpine.$data(app)._crudReady || Alpine.$data(app)._crudShown);
        });
        await assertPageDoesNotScroll(page, 'empty list page');
    } finally {
        await browser.close();
    }
});
