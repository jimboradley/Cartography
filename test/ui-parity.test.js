const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const view = require('../static/offline-view.js');

const read = path => fs.readFileSync(require.resolve(path), 'utf8');
const onlineItem = read('../templates/partials/item.html');
const onlineSection = read('../templates/partials/section.html');
const completedItem = read('../templates/partials/item_completed.html');

const sectionFixture = { id: 12, list_id: 4, name: 'Produce', sort_order: 0, sort_mode: 'manual' };
const itemFixture = {
    id: 27, section_id: 12, name: 'Apples', description: 'Granny Smith',
    quantity: 2, completed: false, uncertain: false, sort_order: 3
};

function classAttribute(markup, className) {
    const escaped = className.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
    return new RegExp('class="[^"]*\\b' + escaped + '\\b[^"]*"').test(markup);
}

function attribute(markup, name) {
    const match = markup.match(new RegExp('(?:^|\\s)' + name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&') + '="([^"]*)"'));
    return match && match[1];
}

test('offline item renders actual identity, state, accessible name, and item content', () => {
    const html = view.item(itemFixture, [sectionFixture]);
    assert.equal(attribute(html, 'id'), 'item-27');
    assert.equal(attribute(html, 'data-item-id'), '27');
    assert.equal(attribute(html, 'data-section-id'), '12');
    assert.equal(attribute(html, 'data-completed'), 'false');
    assert.equal(attribute(html, 'data-sort-order'), '3');
    assert.equal(attribute(html, 'data-sort-name'), 'Apples');
    assert.match(html, /role="checkbox" aria-label="Apples" aria-checked="false"/);
    assert.match(html, /class="item-name[^"]*">Apples<\\/p>/);
    assert.match(html, /class="item-description[^"]*">Granny Smith<\\/p>/);
    assert.match(html, /class="item-quantity[^"]*">2x<\\/span>/);
    assert.match(html, /border-2 border-stone-300/);
    assert.doesNotMatch(html, /bg-pink-400 flex items-center justify-center/);
});

test('offline completed item renders checked state and delete affordance', () => {
    const html = view.item({ ...itemFixture, completed: true }, [sectionFixture]);
    assert.equal(attribute(html, 'data-completed'), 'true');
    assert.match(html, /role="checkbox" aria-label="Apples" aria-checked="true"/);
    assert.match(html, /bg-pink-400 flex items-center justify-center/);
    assert.match(html, /item-completed-delete/);
    assert.match(completedItem, /partials\\/item/);
});

test('offline item action handlers carry the same entity IDs and section IDs', () => {
    const html = view.item(itemFixture, [sectionFixture, { ...sectionFixture, id: 13, name: 'Dairy' }]);
    for (const expression of [
        'toggleItem(27,12)', 'toggleUncertainFetch(27)',
        'moveItemDesktop(27,12,13)', 'deleteItemDirect(27,12)',
        'open-mobile-action'
    ]) assert.ok(html.includes(expression), 'missing action expression: ' + expression);
    assert.match(onlineItem, /toggleItem\(\{\{\.Item\.ID\}\}, \{\{\.Item\.SectionID\}\}\)/);
    assert.match(onlineItem, /moveItemDesktop\(\{\{\$\.Item\.ID\}\}, \{\{\$\.Item\.SectionID\}\}, \{\{\.ID\}\}\)/);
});

test('offline section renders correct header, counts, grouping, and sort mode', () => {
    const bought = { ...itemFixture, id: 28, name: 'Milk', completed: true };
    const html = view.section(sectionFixture, [itemFixture, bought], [sectionFixture], true, 'manual');
    assert.equal(attribute(html, 'id'), 'section-12');
    assert.equal(attribute(html, 'data-section-id'), '12');
    assert.equal(attribute(html, 'data-sort-mode'), 'manual');
    assert.match(html, />Produce<\\/h3>/);
    assert.match(html, /section-counter[^<]*">1\\/2<\\/span>/);
    assert.match(html, /completed-count">1<\\/span>/);
    assert.match(html, /active-items[^>]*>[\\s\\S]*id="item-27"/);
    assert.match(html, /completed-items[^>]*>[\\s\\S]*id="item-28"/);
    assert.ok(html.indexOf('id="item-27"') < html.indexOf('id="item-28"'));
    assert.ok(classAttribute(html, 'completed-wrapper'));
});

test('offline section handles hidden completed and empty states', () => {
    const onlyBought = { ...itemFixture, completed: true };
    const hidden = view.section(sectionFixture, [onlyBought], [sectionFixture], false, 'manual');
    assert.ok(classAttribute(hidden, 'section-group'));
    assert.ok(classAttribute(hidden, 'hidden'));
    assert.ok(classAttribute(hidden, 'completed-wrapper'));
    assert.equal(attribute(hidden, 'data-sort-mode'), 'manual');

    const empty = view.section(sectionFixture, [], [sectionFixture], true, 'disabled');
    assert.ok(classAttribute(empty, 'section-group'));
    assert.ok(classAttribute(empty, 'hidden'));
    assert.equal(attribute(empty, 'data-sort-mode'), 'disabled');
    assert.match(empty, /0\\/0/);
});

test('online templates expose corresponding rendered-state expressions and grouping', () => {
    assert.match(onlineItem, /data-item-id="{{\\.Item\\.ID}}"/);
    assert.match(onlineItem, /data-completed="{{\\.Item\\.Completed}}"/);
    assert.match(onlineItem, /role="checkbox" aria-label="{{\\.Item\\.Name}}" aria-checked="{{\\.Item\\.Completed}}"/);
    assert.match(onlineItem, /toggleItem\(\{\{\\.Item\\.ID\}\}, \{\{\\.Item\\.SectionID\}\}\)/);
    assert.match(onlineSection, /data-sort-mode="{{\\.Section\\.SortMode}}"/);
    assert.match(onlineSection, /<span class="completed-count">\{\{\$completedItems\}\}<\\/span>/);
    assert.match(onlineSection, /{{if \.ShowCompleted}}[\\s\\S]*completed-wrapper/);
    assert.match(onlineSection, /{{range \.Section\.Items}}[\\s\\S]*{{if not \.Completed}}[\\s\\S]*active-items/);
    assert.match(onlineSection, /{{if \.Completed}}[\\s\\S]*completed-items/);
});

test('offline item and section user content is escaped in text and attribute contexts', () => {
    const payload = `'"><img src=x onerror="alert(1)">&`;
    const itemHTML = view.item({ ...itemFixture, name: payload, description: payload }, [sectionFixture]);
    const sectionHTML = view.section({ ...sectionFixture, name: payload }, [], [sectionFixture], true);
    for (const html of [itemHTML, sectionHTML]) {
        assert.ok(html.includes('&lt;img'));
        assert.ok(html.includes('&quot;'));
        assert.ok(html.includes('&#39;'));
        assert.ok(html.includes('&amp;'));
        assert.doesNotMatch(html, /<img\\b/);
    }
    assert.equal(attribute(itemHTML, 'data-item-name'), payload);
    assert.equal(attribute(itemHTML, 'aria-label'), payload);
    assert.equal(attribute(sectionHTML, 'data-name'), payload);
});
