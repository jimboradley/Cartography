const assert = require('node:assert/strict');
const test = require('node:test');
const { chromium } = require('playwright');

const baseURL = process.env.BASE_URL || 'http://127.0.0.1:8080';

test('a family can create a list and see the compact home-list row', async () => {
    const browser = await chromium.launch({ headless: true });
    try {
        const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
        const pageErrors = [];
        page.on('pageerror', error => pageErrors.push(error.message));

        await page.goto(baseURL, { waitUntil: 'networkidle' });
        await page.getByRole('button', { name: 'Create shopping list' }).click();

        const modal = page.locator('.fixed.inset-0').filter({ has: page.locator('form') }).first();
        await modal.locator('input[type="text"]').fill('CI Groceries');
        await modal.locator('form button[type="submit"]').click();

        const row = page.locator('#home-list-1');
        await row.waitFor({ state: 'visible' });
        assert.equal((await row.locator('.home-list-icon').textContent()).trim(), '🛒');

        const classes = await row.getAttribute('class');
        assert.match(classes, /border-0/);
        assert.match(classes, /shadow-none/);
        assert.match(classes, /rounded-none/);

        await page.getByRole('link', { name: /CI Groceries/ }).click();
        await page.waitForURL('**/lists/1');
        assert.deepEqual(pageErrors, []);
    } finally {
        await browser.close();
    }
});

test('the compact list row and its action menu fit on a phone viewport', async () => {
    const browser = await chromium.launch({ headless: true });
    try {
        const page = await browser.newPage({ viewport: { width: 390, height: 844 }, isMobile: true });
        await page.goto(baseURL, { waitUntil: 'networkidle' });

        const row = page.locator('#home-list-1');
        await row.waitFor({ state: 'visible' });
        const menuButton = row.locator('div.relative > button');
        await menuButton.click();

        const menu = row.locator('[x-show="showActions"]');
        await menu.waitFor({ state: 'visible' });
        const bounds = await menu.boundingBox();
        assert.ok(bounds, 'the list action menu should have a rendered bounding box');
        assert.ok(bounds.x >= 0, 'the menu should not extend beyond the left edge');
        assert.ok(bounds.x + bounds.width <= 390, 'the menu should fit within the phone viewport');
        assert.ok(await row.isVisible());
    } finally {
        await browser.close();
    }
});
