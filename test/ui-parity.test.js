const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const view = require('../static/offline-view.js');

const read = path => fs.readFileSync(require.resolve(path), 'utf8');
const onlineItem = read('../templates/partials/item.html');
const onlineSection = read('../templates/partials/section.html');
const completedItem = read('../templates/partials/item_completed.html');

const section = { id: 12, list_id: 4, name: 'Produce', sort_order: 0 };
const item = {
    id: 27, section_id: 12, name: 'Apples', description: 'Granny Smith',
    quantity: 2, completed: false, uncertain: false, sort_order: 3
};

function hasClass(markup, name) {
    return new RegExp('class="[^"]*\\b' + name + '\\b').test(markup);
}

test('online and offline item rows expose the same stable structural and state hooks', () => {
    const offline = view.item(item, [section]);
    for (const selector of [
        'shopping-item', 'drag-handle', 'item-content', 'item-name',
        'item-quantity', 'item-description', 'item-active-actions',
        'item-completed-delete'
    ]) {
        assert.ok(hasClass(onlineItem, selector), 'online item has ' + selector);
        assert.ok(hasClass(offline, selector), 'offline item has ' + selector);
    }
    for (const attribute of ['data-item-id', 'data-section-id', 'data-completed', 'data-sort-order', 'data-sort-name']) {
        assert.ok(onlineItem.includes(attribute), 'online item has ' + attribute);
        assert.ok(offline.includes(attribute), 'offline item has ' + attribute);
    }
    for (const attribute of ['role="checkbox"', 'aria-label=', 'aria-checked=']) {
        assert.ok(onlineItem.includes(attribute), 'online item has ' + attribute);
        assert.ok(offline.includes(attribute), 'offline item has ' + attribute);
    }
});

test('active and completed items retain equivalent completion semantics and controls', () => {
    const active = view.item(item, [section]);
    const bought = view.item({ ...item, completed: true }, [section]);
    assert.match(onlineItem, /aria-checked="{{\.Item\.Completed}}"/);
    assert.match(onlineItem, /{{if \.Item\.Completed}}bg-pink-400/);
    assert.match(onlineItem, /{{if \.Item\.Completed}}<svg/);
    assert.match(onlineItem, /item-completed-delete/);
    assert.match(completedItem, /partials\/item/);
    assert.match(active, /data-completed="false"/);
    assert.match(active, /aria-checked="false"/);
    assert.match(active, /border-2 border-stone-300/);
    assert.match(bought, /data-completed="true"/);
    assert.match(bought, /aria-checked="true"/);
    assert.match(bought, /bg-pink-400/);
    assert.match(bought, /item-completed-delete/);
});

test('online and offline item action menus preserve the supported actions', () => {
    const offline = view.item(item, [section, { ...section, id: 13, name: 'Dairy' }]);
    for (const hook of [
        'toggleUncertainFetch', 'editItem', 'item-move', 'moveItemDesktop',
        'common.delete', 'open-mobile-action', 'items.more_options'
    ]) {
        assert.ok(onlineItem.includes(hook), 'online item has ' + hook);
        assert.ok(offline.includes(hook), 'offline item has ' + hook);
    }
});

test('online and offline section renderers preserve section, header, and completion structure', () => {
    const offline = view.section(section, [item, { ...item, id: 28, completed: true }], [section], true);
    for (const selector of [
        'section-group', 'section-counter', 'active-items',
        'completed-wrapper', 'completed-count', 'completed-items'
    ]) {
        assert.ok(hasClass(onlineSection, selector), 'online section has ' + selector);
        assert.ok(hasClass(offline, selector), 'offline section has ' + selector);
    }
    for (const attribute of ['data-section-id', 'data-sort-mode', ':aria-expanded']) {
        assert.ok(onlineSection.includes(attribute), 'online section has ' + attribute);
        assert.ok(offline.includes(attribute), 'offline section has ' + attribute);
    }
    assert.ok(onlineSection.includes('toggleAllItems('));
    assert.ok(offline.includes('toggleAllItems('));
    assert.ok(onlineSection.includes('submitQuickAdd('));
    assert.ok(offline.includes('submitQuickAdd('));
});

test('offline parity fixtures keep representative user strings escaped in item and section output', () => {
    const payload = `'"><img src=x onerror="alert(1)">&`;
    const escaped = view.item({ ...item, name: payload, description: payload }, [section]);
    const escapedSection = view.section({ ...section, name: payload }, [], [section], true);
    for (const html of [escaped, escapedSection]) {
        assert.ok(html.includes('&lt;img'));
        assert.ok(html.includes('&quot;'));
        assert.ok(html.includes('&amp;'));
        assert.doesNotMatch(html, /<img\\b/);
    }
});
