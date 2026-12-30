const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const vm = require('node:vm');

const template = fs.readFileSync(path.join(__dirname, '..', '..', 'views', 'isitprime.templ'), 'utf8');
const pageScript = template.match(/<script>([\s\S]*?)<\/script>/);
assert.ok(pageScript, 'is-it-prime page script exists');

class MockElement {
    constructor() {
        this.style = { display: 'none' };
        this.children = [];
        this.listeners = {};
        this.textContent = '';
        this.innerHTML = '';
        this.value = '';
    }

    addEventListener(event, callback) {
        this.listeners[event] = callback;
    }

    querySelector(selector) {
        assert.equal(selector, 'button[type="submit"]');
        return this.submitButton;
    }

    replaceChildren() {
        this.children = [];
    }

    appendChild(child) {
        this.children.push(child);
    }

    get childElementCount() {
        return this.children.length;
    }
}

function loadPage(responses) {
    const ids = [
        'isPrimeForm', 'resultContainer', 'errorContainer', 'resultText',
        'primeTypesContainer', 'primeTypesList', 'twinPrimePartners',
        'cousinPrimePartners', 'sexyPrimePartners', 'emirpPrimePartners',
        'circularPrimePartners', 'sophieGermainPrimePartners', 'safePrimePartners',
        'unpairedPrimeTypes', 'semiprimeText', 'numberToCheck'
    ];
    const elements = Object.fromEntries(ids.map(id => [id, new MockElement()]));
    elements.isPrimeForm.submitButton = new MockElement();
    elements.isPrimeForm.submitButton.textContent = 'Check';
    let responseIndex = 0;
    const document = {
        addEventListener(event, callback) {
            assert.equal(event, 'DOMContentLoaded');
            callback();
        },
        getElementById(id) {
            assert.ok(elements[id], `page element ${id} exists`);
            return elements[id];
        },
        createElement(tag) {
            assert.equal(tag, 'li');
            return new MockElement();
        }
    };
    const context = {
        document,
        fetch: async () => ({ ok: true, json: async () => responses[responseIndex++] }),
    };
    vm.runInNewContext(pageScript[1], context);
    return { elements, submit: elements.isPrimeForm.listeners.submit };
}

test('shows every supported partner and clears them on a later composite submission', async () => {
    const { elements, submit } = loadPage([
        {
            isPrime: true,
            isSemiprime: false,
            primeTypes: ['Prime', 'Circular Prime', 'Cousin Prime'],
            twinPrimePartners: ['199'],
            cousinPrimePartners: ['193'],
            sexyPrimePartners: ['191'],
            emirpPrimePartners: [],
            circularPrimePartners: ['971', '719'],
            sophieGermainPrimePartners: [],
            safePrimePartners: []
        },
        {
            isPrime: true,
            isSemiprime: false,
            primeTypes: ['Prime', 'Sophie Germain Prime', 'Safe Prime'],
            twinPrimePartners: ['3', '7'],
            cousinPrimePartners: [],
            sexyPrimePartners: ['11'],
            emirpPrimePartners: [],
            circularPrimePartners: [],
            sophieGermainPrimePartners: ['11'],
            safePrimePartners: ['2']
        },
        {
            isPrime: false,
            isSemiprime: true,
            primeTypes: [],
            twinPrimePartners: [],
            cousinPrimePartners: [],
            sexyPrimePartners: [],
            emirpPrimePartners: [],
            circularPrimePartners: [],
            sophieGermainPrimePartners: [],
            safePrimePartners: []
        }
    ]);

    await submit({ preventDefault() {} });
    await new Promise(resolve => setImmediate(resolve));

    assert.match(elements.twinPrimePartners.textContent, /199/);
    assert.match(elements.cousinPrimePartners.textContent, /193/);
    assert.match(elements.sexyPrimePartners.textContent, /191/);
    assert.match(elements.emirpPrimePartners.textContent, /No emirp partner/);
    assert.match(elements.circularPrimePartners.textContent, /971, 719/);
    assert.match(elements.sophieGermainPrimePartners.textContent, /No Sophie Germain partner/);
    assert.match(elements.safePrimePartners.textContent, /No safe prime partner/);
    assert.equal(elements.unpairedPrimeTypes.style.display, 'block');

    await submit({ preventDefault() {} });
    await new Promise(resolve => setImmediate(resolve));

    assert.match(elements.sophieGermainPrimePartners.textContent, /11/);
    assert.match(elements.safePrimePartners.textContent, /2/);
    assert.match(elements.cousinPrimePartners.textContent, /No cousin prime partner/);
    assert.match(elements.circularPrimePartners.textContent, /No circular prime partner/);

    await submit({ preventDefault() {} });
    await new Promise(resolve => setImmediate(resolve));

    for (const id of [
        'twinPrimePartners', 'cousinPrimePartners', 'sexyPrimePartners',
        'emirpPrimePartners', 'circularPrimePartners', 'sophieGermainPrimePartners',
        'safePrimePartners', 'unpairedPrimeTypes'
    ]) {
        assert.equal(elements[id].style.display, 'none', `${id} should be hidden for composites`);
    }
    assert.equal(elements.semiprimeText.style.display, 'block');
    assert.equal(elements.isPrimeForm.submitButton.disabled, false);
});