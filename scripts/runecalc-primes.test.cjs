const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const vm = require('node:vm');

const template = fs.readFileSync(path.join(__dirname, '..', 'views', 'runecalc.tmpl'), 'utf8');

function extractFunction(name) {
    const signature = `function ${name}(`;
    const start = template.indexOf(signature);
    assert.notEqual(start, -1, `template is missing ${name}`);

    const bodyStart = template.indexOf('{', start + signature.length);
    let depth = 0;
    let quote = null;
    let escaped = false;
    let lineComment = false;
    let blockComment = false;

    for (let index = bodyStart; index < template.length; index++) {
        const character = template[index];
        const nextCharacter = template[index + 1];

        if (lineComment) {
            if (character === '\n') lineComment = false;
            continue;
        }
        if (blockComment) {
            if (character === '*' && nextCharacter === '/') {
                blockComment = false;
                index++;
            }
            continue;
        }
        if (quote) {
            if (escaped) {
                escaped = false;
            } else if (character === '\\') {
                escaped = true;
            } else if (character === quote) {
                quote = null;
            }
            continue;
        }
        if (character === '/' && nextCharacter === '/') {
            lineComment = true;
            index++;
            continue;
        }
        if (character === '/' && nextCharacter === '*') {
            blockComment = true;
            index++;
            continue;
        }
        if (character === '"' || character === "'" || character === '`') {
            quote = character;
            continue;
        }
        if (character === '{') depth++;
        if (character === '}' && --depth === 0) return template.slice(start, index + 1);
    }

    assert.fail(`could not find the end of ${name}`);
}

const primeFunctions = [
    'isPrime',
    'isEmirp',
    'isCircularPrime',
    'isPalindromicPrime',
    'isMersennePrime',
    'isSophieGermainPrime',
    'hasPrimeNeighbor',
    'isTwinPrime',
    'isCousinPrime',
    'isSexyPrime',
    'isSafePrime',
    'isPowerOfTwo',
    'isFermatPrime',
    'isSemiPrime',
];

function makeDocument(filter, theme = 'light') {
    const container = {
        children: [],
        set innerHTML(value) {
            this.html = value;
            this.children = [];
        },
        appendChild(child) {
            this.children.push(child);
        },
    };

    return {
        container,
        document: {
            documentElement: { getAttribute: () => theme === 'light' ? null : theme },
            getElementById(id) {
                if (id === 'gp-visualization') return container;
                if (id === 'prime-filter') return { value: filter };
                assert.fail(`unexpected element id ${id}`);
            },
            createElement() {
                const element = {
                    children: [],
                    classListValues: [],
                    classList: { add: (value) => element.classListValues.push(value) },
                    style: {},
                    appendChild(child) {
                        this.children.push(child);
                    },
                };
                return element;
            },
        },
    };
}

function loadCalculator({ filter = 'all', value = 13, theme = 'light' } = {}) {
    const { document, container } = makeDocument(filter, theme);
    const source = [
        ...primeFunctions,
        'calculateWordValue',
        'updateGPView',
    ].map(extractFunction).join('\n');
    const context = {
        document,
        Number,
        Math,
        parseInt,
        getRuneValue: () => value,
        transposeRuneToLatin: (word) => word,
    };
    vm.runInNewContext(`${source}\nthis.calculator = { ${[...primeFunctions, 'updateGPView'].join(', ')} };`, context);
    return { calculator: context.calculator, container };
}

test('rune calculator matches every Is It Prime classification', () => {
    const { calculator } = loadCalculator();
    const cases = [
        ['Prime', 'isPrime', 13],
        ['Emirp', 'isEmirp', 13],
        ['Circular Prime', 'isCircularPrime', 13],
        ['Palindromic Prime', 'isPalindromicPrime', 11],
        ['Twin Prime', 'isTwinPrime', 13],
        ['Cousin Prime', 'isCousinPrime', 13],
        ['Sexy Prime', 'isSexyPrime', 13],
        ['Sophie Germain Prime', 'isSophieGermainPrime', 11],
        ['Safe Prime', 'isSafePrime', 5],
        ['Mersenne Prime', 'isMersennePrime', 7],
        ['Fermat Prime', 'isFermatPrime', 17],
    ];

    for (const [classification, functionName, prime] of cases) {
        assert.equal(calculator[functionName](prime), true, `${prime} should be a ${classification}`);
        assert.equal(calculator[functionName](15), false, `15 should not be a ${classification}`);
    }

    assert.equal(calculator.isSemiPrime(15), true, '15 should remain highlighted as a semiprime');
    assert.equal(calculator.isSemiPrime(13), false, 'a prime should not be highlighted as a semiprime');
});

test('neighbor classifications check both directions and ignore nonpositive neighbors', () => {
    const { calculator } = loadCalculator();

    assert.equal(calculator.isTwinPrime(3), true, '3 should match its prime neighbor 5');
    assert.equal(calculator.isCousinPrime(3), true, '3 should match its prime neighbor 7');
    assert.equal(calculator.isSexyPrime(7), true, '7 should match its prime neighbor 13');
    assert.equal(calculator.isTwinPrime(2), false, '0 and 4 are not prime neighbors of 2');
    assert.equal(calculator.isCousinPrime(5), false, '1 and 9 are not prime neighbors of 5');
});

test('Fermat checks require a power-of-two exponent', () => {
    const { calculator } = loadCalculator();

    assert.equal(calculator.isPowerOfTwo(8), true);
    assert.equal(calculator.isPowerOfTwo(6), false);
    assert.equal(calculator.isPowerOfTwo(3), false);
    assert.equal(calculator.isFermatPrime(17), true);
    assert.equal(calculator.isFermatPrime(257), true);
    assert.equal(calculator.isFermatPrime(97), false);
    assert.equal(calculator.isFermatPrime(9), false, '2^3 + 1 is not a Fermat prime');
});

test('each Prime-tab filter highlights its word and line sum and reports a tooltip', () => {
    const cases = [
        ['prime', 13, 'gp-word-prime', 'gp-line-sum-prime', 'Prime'],
        ['emirp', 13, 'gp-word-emirp', 'gp-line-sum-emirp', 'Emirp'],
        ['circular', 13, 'gp-word-circular-prime', 'gp-line-sum-circular-prime', 'Circular Prime'],
        ['palindromic', 11, 'gp-word-palindromic-prime', 'gp-line-sum-palindromic-prime', 'Palindromic Prime'],
        ['twin', 13, 'gp-word-twin-prime', 'gp-line-sum-twin-prime', 'Twin Prime'],
        ['cousin', 13, 'gp-word-cousin-prime', 'gp-line-sum-cousin-prime', 'Cousin Prime'],
        ['sexy', 13, 'gp-word-sexy-prime', 'gp-line-sum-sexy-prime', 'Sexy Prime'],
        ['sophie', 11, 'gp-word-sophie-germain-prime', 'gp-line-sum-sophie-germain-prime', 'Sophie Germain Prime'],
        ['safe', 5, 'gp-word-safe-prime', 'gp-line-sum-safe-prime', 'Safe Prime'],
        ['mersenne', 7, 'gp-word-mersenne-prime', 'gp-line-sum-mersenne-prime', 'Mersenne Prime'],
        ['fermat', 17, 'gp-word-fermat-prime', 'gp-line-sum-fermat-prime', 'Fermat Prime'],
        ['semi', 15, 'gp-word-semi-prime', 'gp-line-sum-semi-prime', 'Semi-Prime'],
    ];

    for (const [filter, value, wordClass, sumClass, tooltip] of cases) {
        const { calculator, container } = loadCalculator({ filter, value });
        calculator.updateGPView('x');
        const [line] = container.children;
        const [word] = line.children;
        const sum = line.children[1];

        assert.ok(word.classListValues.includes(wordClass), `${filter} word should use ${wordClass}`);
        assert.equal(sum.className, sumClass, `${filter} line sum should use ${sumClass}`);
        assert.match(word.title, new RegExp(tooltip));
        assert.match(sum.title, new RegExp(tooltip));
    }
});

test('All Primes gradients include overlapping families in light and dark themes', () => {
    const colors = {
        light: ['#795548', '#607d8b', '#9b59b6'],
        dark: ['#5d4037', '#455a64', '#6c3483'],
    };

    for (const theme of ['light', 'dark']) {
        const { calculator, container } = loadCalculator({ filter: 'all', value: 13, theme });
        calculator.updateGPView('x');
        const [line] = container.children;
        const [word] = line.children;
        const sum = line.children[1];

        assert.ok(word.classListValues.includes('multi-color'));
        assert.equal(sum.className, 'gp-line-sum-multi-color');
        for (const color of colors[theme]) {
            assert.ok(word.style.background.includes(color), `${theme} word gradient should include ${color}`);
            assert.ok(sum.style.background.includes(color), `${theme} sum gradient should include ${color}`);
        }
        for (const classification of ['Twin Prime', 'Cousin Prime', 'Sexy Prime']) {
            assert.match(word.title, new RegExp(classification));
            assert.match(sum.title, new RegExp(classification));
        }
    }
});

test('Prime tab offers filters and legend entries for all added families', () => {
    for (const [filter, label] of [
        ['twin', 'Twin Prime'],
        ['cousin', 'Cousin Prime'],
        ['sexy', 'Sexy Prime'],
        ['safe', 'Safe Prime'],
        ['fermat', 'Fermat Prime'],
    ]) {
        assert.match(template, new RegExp(`<option value="${filter}">${label}</option>`));
        assert.ok(template.includes(`>${label}</span>`), `missing ${label} legend entry`);
    }
});