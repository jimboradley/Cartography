const assert = require('node:assert/strict');
const test = require('node:test');
const { chromium } = require('playwright');

const baseURL = process.env.BASE_URL || 'http://127.0.0.1:8080';

async function assertPageDoesNotScroll(page, label) {
    const metrics = await page.evaluate(() => ({
        viewport: document.documentElement.clientHeight,
        document: document.documentElement.scrollHeight,
        body: document.body.scrollHeight,
        page: document.querySelector('.page-viewport')?.getBoundingClientRect().height
    }));
    assert.ok(
        Math.max(metrics.document, metrics.body) <= metrics.viewport + 1,
        `${label} should not scroll when its content fits: ${JSON.stringify(metrics)}`
    );
}

test('short home and empty-list pages do not gain phantom vertical scroll', async () => {
    const browser = await chromium.launch({ headless: true });
    try {
        const page = await browser.newPage({ viewport: { width: 390, height: 844 }, isMobile: true });
        await page.goto(baseURL, { waitUntil: 'networkidle' });
        await page.waitForFunction(() => {
            const app = document.querySelector('[x-data="homePage()"]');
            return app && (Alpine.$data(app)._crudReady || Alpine.$data(app)._crudShown);
        });
        await assertPageDoesNotScroll(page, 'home page');

        await page.locator('[data-testid="create-list-button"]:visible').first().click();
        const modal = page.locator('.fixed.inset-0').filter({ has: page.locator('form') }).first();
        await modal.locator('input[type="text"]').fill(`Viewport ${process.pid} ${Date.now()}`);
        await modal.locator('form button[type="submit"]').click();
        await modal.waitFor({ state: 'hidden' });

        const row = page.locator('#lists-container [id^="home-list-"]').first();
        await row.waitFor({ state: 'visible' });
        await row.locator('a[href^="/lists/"]').first().click();
        await page.waitForURL(/\/lists\/\d+/);
        await page.waitForFunction(() => {
            const app = document.querySelector('[data-list-id]');
            return app && (Alpine.$data(app)._crudReady || Alpine.$data(app)._crudShown);
        });
        await assertPageDoesNotScroll(page, 'empty list page');
    } finally {
        await browser.close();
    }
});
