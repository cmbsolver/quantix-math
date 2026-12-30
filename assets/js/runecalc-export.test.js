'use strict';

const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const vm = require('node:vm');

const exportScript = fs.readFileSync(path.join(__dirname, 'runecalc-export.js'), 'utf8');
const template = fs.readFileSync(path.join(__dirname, '../../views/runecalc.templ'), 'utf8');
const context = { window: {} };
vm.runInNewContext(exportScript, context);

const renderPrimeSelections = context.window.RuneCalcPDFExport.renderPrimeSelections;
const primeFilterMarkup = template.match(/<select id="prime-filter"[^>]*>([\s\S]*?)<\/select>/);
assert.ok(primeFilterMarkup, 'rune calculator prime-filter select exists');

const options = Array.from(primeFilterMarkup[1].matchAll(/<option value="([^"]+)">([^<]+)<\/option>/g), match => ({
    value: match[1],
    textContent: match[2]
}));

test('renders a labeled Prime section for every highlight and restores the selection', () => {
    const primeFilter = { options, value: 'emirp' };
    const refreshedSelections = [];
    const sectionTitles = [];

    renderPrimeSelections(
        primeFilter,
        value => refreshedSelections.push(value),
        option => sectionTitles.push(`Prime — ${option.label}`)
    );

    assert.deepEqual(sectionTitles, [
        'Prime — All Primes',
        'Prime — Prime',
        'Prime — Circular Prime',
        'Prime — Emirp',
        'Prime — Palindromic Prime',
        'Prime — Mersenne Prime',
        'Prime — Sophie Germain Prime',
        'Prime — Semi-Prime'
    ]);
    assert.deepEqual(refreshedSelections, [...options.map(option => option.value), 'emirp']);
    assert.equal(primeFilter.value, 'emirp');
});

test('restores and refreshes the original selection when rendering fails', () => {
    const primeFilter = { options, value: 'sophie' };
    const refreshedSelections = [];

    assert.throws(() => renderPrimeSelections(
        primeFilter,
        value => refreshedSelections.push(value),
        option => {
            if (option.value === 'circular') throw new Error('render failed');
        }
    ), /render failed/);

    assert.deepEqual(refreshedSelections, ['all', 'prime', 'circular', 'sophie']);
    assert.equal(primeFilter.value, 'sophie');
});