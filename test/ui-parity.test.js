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

function hasClass(markup, name) {
    const classes = [...markup.matchAll(/class="([^"]*)"/g)];
    return classes.some(([, value]) => value.split(/\s+/).includes(name));
}

function getAttribute(markup, name) {
    const prefix = name + '="';
    const start = markup.indexOf(prefix);
    if (start < 0) return undefined;
    const valueStart = start + prefix.length;
    return markup.slice(valueStart, markup.indexOf('"', valueStart));
}

test('offline item renders identity, state, accessible name, and content', () => {
    const html = view.item(itemFixture, [sectionFixture]);
    assert.equal(getAttribute(html, 'id'), 'item-27');
    assert.equal(getAttribute(html, 'data-item-id'), '27');
    assert.equal(getAttribute(html, 'data-section-id'), '12');
    assert.equal(getAttribute(html, 'data-completed'), 'false');
    assert.equal(getAttribute(html, 'data-sort-order'), '3');
    assert.equal(getAttribute(html, 'data-sort-name'), 'Apples');
    assert.ok(html.includes('role="checkbox" aria-label="Apples" aria-checked="false"'));
    assert.ok(html.includes('class="item-name text-sm text-stone-700 dark:text-stone-200 line-clamp-2 break-words">Apples</p>'));
    assert.ok(html.includes('class="item-description text-xs text-stone-400 dark:text-stone-500 line-clamp-2 break-words mt-0.5">Granny Smith</p>'));
    assert.ok(html.includes('class="item-quantity px-1.5 py-0.5 text-xs font-medium bg-stone-100 dark:bg-stone-700 text-stone-600 dark:text-stone-300 rounded-full flex-shrink-0">2x</span>'));
    assert.ok(html.includes('border-2 border-stone-300'));
    assert.ok(!html.includes('bg-pink-400 flex items-center justify-center'));
});

test('offline completed item renders checked state and delete affordance', () => {
    const html = view.item({ ...itemFixture, completed: true }, [sectionFixture]);
    assert.equal(getAttribute(html, 'data-completed'), 'true');
    assert.ok(html.includes('role="checkbox" aria-label="Apples" aria-checked="true"'));
    assert.ok(html.includes('bg-pink-400 flex items-center justify-center'));
    assert.ok(html.includes('item-completed-delete'));
    assert.ok(completedItem.includes('partials/item'));
});

test('offline item action handlers carry entity and section IDs', () => {
    const html = view.item(itemFixture, [sectionFixture, { ...sectionFixture, id: 13, name: 'Dairy' }]);
    for (const expression of [
        'toggleItem(27,12)', 'toggleUncertainFetch(27)',
        'moveItemDesktop(27,12,13)', 'deleteItemDirect(27,12)',
        'open-mobile-action'
    ]) assert.ok(html.includes(expression), 'missing action expression: ' + expression);
    assert.ok(onlineItem.includes('toggleItem({{.Item.ID}}, {{.Item.SectionID}})'));
    assert.ok(onlineItem.includes('moveItemDesktop({{$.Item.ID}}, {{$.Item.SectionID}}, {{.ID}})'));
});

test('offline section renders header, counts, grouping, and sort mode', () => {
    const bought = { ...itemFixture, id: 28, name: 'Milk', completed: true };
    const html = view.section(sectionFixture, [itemFixture, bought], [sectionFixture], true, 'manual');
    assert.equal(getAttribute(html, 'id'), 'section-12');
    assert.equal(getAttribute(html, 'data-section-id'), '12');
    assert.equal(getAttribute(html, 'data-sort-mode'), 'manual');
    assert.ok(html.includes('>Produce</h3>'));
    assert.ok(html.includes('section-counter flex-shrink-0">1/2</span>'));
    assert.ok(html.includes('completed-count">1</span>'));
    assert.ok(html.includes('active-items items-sortable'));
    assert.ok(html.includes('completed-items'));
    assert.ok(html.indexOf('id="item-27"') < html.indexOf('id="item-28"'));
    assert.equal(getAttribute(html.slice(html.indexOf('id="item-27"')), 'aria-checked'), 'false');
    assert.equal(getAttribute(html.slice(html.indexOf('id="item-28"')), 'aria-checked'), 'true');
    assert.equal((html.match(/class="[^"]*active-items/g) || []).length, 1);
    assert.equal((html.match(/class="[^"]*completed-items/g) || []).length, 1);
    assert.ok(hasClass(html, 'completed-wrapper'));
});

test('offline section handles hidden completed and empty states', () => {
    const onlyBought = { ...itemFixture, completed: true };
    const hidden = view.section(sectionFixture, [onlyBought], [sectionFixture], false, 'manual');
    assert.ok(hasClass(hidden, 'section-group'));
    assert.ok(hasClass(hidden, 'hidden'));
    assert.ok(hasClass(hidden, 'completed-wrapper'));
    assert.ok(hasClass(hidden, 'hidden'));
    assert.equal(getAttribute(hidden, 'data-section-id'), '12');
    assert.ok(!hidden.includes('id="item-27"') || getAttribute(hidden, 'data-completed') === 'true');
    assert.equal(getAttribute(hidden, 'data-sort-mode'), 'manual');

    const empty = view.section(sectionFixture, [], [sectionFixture], true, 'disabled');
    assert.ok(hasClass(empty, 'section-group'));
    assert.ok(hasClass(empty, 'hidden'));
    assert.equal(getAttribute(empty, 'data-sort-mode'), 'disabled');
    assert.ok(empty.includes('section-counter flex-shrink-0">0/0</span>'));
});

test('online templates retain equivalent state and grouping expressions', () => {
    assert.ok(onlineItem.includes('data-item-id="{{.Item.ID}}"'));
    assert.ok(onlineItem.includes('data-completed="{{.Item.Completed}}"'));
    assert.ok(onlineItem.includes('role="checkbox" aria-label="{{.Item.Name}}" aria-checked="{{.Item.Completed}}"'));
    assert.ok(onlineItem.includes('toggleItem({{.Item.ID}}, {{.Item.SectionID}})'));
    assert.ok(onlineSection.includes('data-sort-mode="{{.Section.SortMode}}"'));
    assert.ok(onlineSection.includes('<span class="completed-count">{{$completedItems}}</span>'));
    assert.ok(onlineSection.includes('{{if .ShowCompleted}}'));
    assert.ok(onlineSection.includes('{{if not .Completed}}'));
    assert.ok(onlineSection.includes('{{if .Completed}}'));
});

test('offline item and section content is escaped in text and attribute contexts', () => {
    const payload = `'"><img src=x onerror="alert(1)">&`;
    const itemHTML = view.item({ ...itemFixture, name: payload, description: payload }, [sectionFixture]);
    const sectionHTML = view.section({ ...sectionFixture, name: payload }, [], [sectionFixture], true);
    for (const html of [itemHTML, sectionHTML]) {
        assert.ok(html.includes('&lt;img'));
        assert.ok(html.includes('&quot;'));
        assert.ok(html.includes('&#39;'));
        assert.ok(html.includes('&amp;'));
        assert.ok(!html.includes('<img'));
    }
    assert.ok(itemHTML.includes('data-item-name="&#39;&quot;&gt;&lt;img'));
    assert.ok(itemHTML.includes('aria-label="&#39;&quot;&gt;&lt;img'));
    assert.ok(sectionHTML.includes('data-name="&#39;&quot;&gt;&lt;img'));
});


test('mobile action has an accessible name and complete action payload', () => {
    const html = view.item(itemFixture, [sectionFixture]);
    const button = html.match(/<button[^>]*open-mobile-action[^>]*>/)?.[0];
    assert.ok(button, 'mobile action button should render');
    assert.ok(button.includes(':aria-label="t(\'items.more_options\')"'));
    for (const attribute of ['data-item-id="27"', 'data-item-name="Apples"',
        'data-item-description="Granny Smith"', 'data-item-quantity="2"',
        'data-section-id="12"', 'data-uncertain="false"']) {
        assert.ok(button.includes(attribute), 'mobile action missing ' + attribute);
    }
});

test('escaping preserves exact text and attribute values', () => {
    const payload = `'"><img src=x onerror="alert(1)">&`;
    const html = view.item({ ...itemFixture, name: payload, description: payload }, [sectionFixture]);
    const encoded = '&#39;&quot;&gt;&lt;img src=x onerror=&quot;alert(1)&quot;&gt;&amp;';
    assert.ok(html.includes(`aria-label="${encoded}"`));
    assert.ok(html.includes(`data-item-name="${encoded}"`));
    assert.ok(html.includes(`class="item-name text-sm text-stone-700 dark:text-stone-200 line-clamp-2 break-words">${encoded}</p>`));
    assert.ok(html.includes(`class="item-description text-xs text-stone-400 dark:text-stone-500 line-clamp-2 break-words mt-0.5">${encoded}</p>`));
});
