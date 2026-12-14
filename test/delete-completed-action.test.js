const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');

const read = path => fs.readFileSync(require.resolve(path), 'utf8');

test('delete checked items appears once in each responsive header', () => {
    const html = read('../templates/list.html');
    const desktopStart = html.indexOf('class="hidden md:flex items-center gap-3"');
    const mobileStart = html.indexOf('class="flex md:hidden items-center gap-2"');
    const desktop = html.slice(desktopStart, mobileStart);
    const mobile = html.slice(mobileStart, html.indexOf('<!-- Progress bar', mobileStart));

    for (const controls of [desktop, mobile]) {
        assert.equal((controls.match(/@click="deleteCompletedItems\\(\\)"/g) || []).length, 1);
        assert.equal((controls.match(/x-show="stats\\.completed > 0"/g) || []).length, 1);
        assert.equal((controls.match(/:aria-label="t\\('settings\\.delete_completed'\\)"/g) || []).length, 1);
    }
    assert.doesNotMatch(html, /<!-- Delete completed items -->/);
    assert.doesNotMatch(html, /border-t border-stone-100 dark:border-stone-700 pt-6[\\s\\S]{0,700}deleteCompletedItems\\(\\)/);
});

test('online delete action retains confirmation, server deletion, feedback, and does not depend on Settings', () => {
    const app = read('../static/app.js');
    const start = app.indexOf('async deleteCompletedItems()');
    const end = app.indexOf('// Remove all completed items from DOM (no server fetch)', start);
    const method = app.slice(start, end);
    assert.match(method, /confirm\(t\('confirm\.delete_completed_items'\)\)/);
    assert.match(method, /fetch\('\/items\/delete-completed'/);
    assert.match(method, /this\.removeAllCompletedItemsFromDOM\(\)/);
    assert.doesNotMatch(method, /showSettings/);
});

test('offline delete action remains scoped to the current list and removes checked items locally', () => {
    const app = read('../static/offline-app.js');
    const start = app.indexOf('async deleteCompletedItems()');
    const end = app.indexOf('async adjustQuantity', start);
    const method = app.slice(start, end);
    assert.match(method, /section\.list_id === this\.currentListId\(\)/);
    assert.match(method, /item\.completed/);
    assert.match(method, /this\.crudBatch\(/);
    assert.doesNotMatch(method, /showSettings/);
});

test('offline rendering refreshes the same completed count used by the header action', () => {
    const app = read('../static/offline-app.js');
    assert.match(app, /const stats = \{ total: items\.length, completed: items\.filter\(item => item\.completed\)\.length/);
    assert.match(app, /this\.stats = stats;/);
});
