const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');

const read = path => fs.readFileSync(require.resolve(path), 'utf8');

test('delete checked items appears once in each responsive header', () => {
    const html = read('../templates/list.html');
    const desktopStart = html.indexOf('class="hidden md:flex items-center gap-3"');
    const mobileStart = html.indexOf('class="flex md:hidden items-center gap-2"');
    const progressStart = html.indexOf('<!-- Progress bar', mobileStart);
    assert.notEqual(desktopStart, -1);
    assert.notEqual(mobileStart, -1);
    assert.notEqual(progressStart, -1);

    const desktop = html.slice(desktopStart, mobileStart);
    const mobile = html.slice(mobileStart, progressStart);
    for (const controls of [desktop, mobile]) {
        assert.equal(controls.split('@click="deleteCompletedItems()"').length - 1, 1);
        assert.equal(controls.split('x-show="stats.completed > 0"').length - 1, 1);
        assert.equal(controls.split(':aria-label="t(\'settings.delete_completed\')"').length - 1, 1);
    }
    assert.equal(html.split('@click="deleteCompletedItems()"').length - 1, 2);
    assert.doesNotMatch(html, /<!-- Delete completed items -->/);
});

test('online delete action retains confirmation, server deletion, feedback, and does not depend on Settings', () => {
    const app = read('../static/app.js');
    const start = app.indexOf('async deleteCompletedItems()');
    const end = app.indexOf('// Remove all completed items from DOM (no server fetch)', start);
    const method = app.slice(start, end);
    assert.match(method, /confirm\(t\('confirm\.delete_completed_items'\)\)/);
    assert.match(method, /fetch\(`\/items\/delete-completed\?list_id=\$\{encodeURIComponent\(listId\)\}`/);
    assert.match(method, /const listId = this\.currentListId\(\)/);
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


test('completed-item deletion WebSocket events are scoped to the list that initiated them', () => {
    const app = read('../static/app.js');
    const start = app.indexOf("case 'completed_items_deleted':");
    const end = app.indexOf("case 'pong':", start);
    const handler = app.slice(start, end);
    assert.match(handler, /String\(message\.data\?\.list_id\) !== String\(this\.currentListId\(\)\)/);

    const items = read('../handlers/items.go');
    assert.match(items, /BroadcastUpdate\(c,\\s*['"]completed_items_deleted['"],\\s*map\[string\]int64\{[^}]*"list_id": listID/);
});
