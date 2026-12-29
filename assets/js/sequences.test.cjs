const assert = require('node:assert/strict');
const test = require('node:test');

const { buildSequenceURL, getSequenceInfo, requestSequence } = require('./sequences.js');

test('builds a bounded list request with the selected index base', () => {
    assert.equal(
        buildSequenceURL({ type: 'fibonacci', count: '20', indexBase: 1 }),
        '/api/sequences?type=fibonacci&indexBase=1&count=20',
    );
});

test('builds an indexed lookup request without changing the selected position', () => {
    assert.equal(
        buildSequenceURL({ type: 'factorials', index: '21', indexBase: 0 }),
        '/api/sequences?type=factorials&indexBase=0&index=21',
    );
});

test('requests and returns exact decimal-string values from the API', async () => {
    const expected = {
        type: 'fibonacci',
        indexBase: 0,
        terms: [{ index: 100, value: '354224848179261915075' }],
    };
    let requestedURL;
    const response = await requestSequence(
        { type: 'fibonacci', index: '100', indexBase: 0 },
        async function (url) {
            requestedURL = url;
            return { ok: true, json: async () => expected };
        },
    );

    assert.equal(requestedURL, '/api/sequences?type=fibonacci&indexBase=0&index=100');
    assert.deepEqual(response, expected);
    assert.equal(typeof response.terms[0].value, 'string');
});

test('surfaces API errors to the page', async () => {
    await assert.rejects(
        requestSequence(
            { type: 'fibonacci', count: '0', indexBase: 0 },
            async () => ({ ok: false, status: 400, text: async () => 'count out of range' }),
        ),
        { message: 'count out of range' },
    );
});

test('provides display information without computing sequence values', () => {
    assert.equal(getSequenceInfo('pell').name, 'Pell numbers');
    assert.equal(getSequenceInfo('unknown'), undefined);
});