const assert = require('node:assert/strict');
const test = require('node:test');

const { generateSequence } = require('./sequences.js');

test('generates the documented sequence prefixes', () => {
    const cases = [
        ['primes', 10, ['2', '3', '5', '7', '11', '13', '17', '19', '23', '29']],
        ['fibonacci', 10, ['0', '1', '1', '2', '3', '5', '8', '13', '21', '34']],
        ['lucas', 10, ['2', '1', '3', '4', '7', '11', '18', '29', '47', '76']],
        ['triangular', 6, ['1', '3', '6', '10', '15', '21']],
        ['squares', 6, ['1', '4', '9', '16', '25', '36']],
        ['cubes', 6, ['1', '8', '27', '64', '125', '216']],
        ['powers-of-two', 8, ['1', '2', '4', '8', '16', '32', '64', '128']],
        ['factorials', 7, ['1', '1', '2', '6', '24', '120', '720']],
        ['pell', 8, ['0', '1', '2', '5', '12', '29', '70', '169']],
    ];

    for (const [type, count, expected] of cases) {
        assert.deepEqual(generateSequence(type, count), expected, `${type} prefix`);
    }
});

test('preserves exact values beyond JavaScript safe integer precision', () => {
    assert.equal(generateSequence('fibonacci', 101)[100], '354224848179261915075');
    assert.equal(generateSequence('factorials', 22)[21], '51090942171709440000');
});

test('rejects unknown sequences and counts outside the 1–500 range', () => {
    for (const count of [0, -1, 1.5, 501, NaN, '5']) {
        assert.throws(() => generateSequence('fibonacci', count), RangeError);
    }
    assert.throws(() => generateSequence('not-a-sequence', 5), RangeError);
});

test('generates exactly 500 prime and factorial terms at the upper boundary', () => {
    const primes = generateSequence('primes', 500);
    assert.equal(primes.length, 500);
    assert.equal(primes[499], '3571');

    const factorials = generateSequence('factorials', 500);
    assert.equal(factorials.length, 500);
    assert.equal(factorials[0], '1');
    assert.ok(factorials[499].length > 1000);
});