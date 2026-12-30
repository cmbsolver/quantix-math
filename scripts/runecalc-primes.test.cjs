const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const vm = require('node:vm');

const template = fs.readFileSync(path.join(__dirname, '..', 'views', 'runecalc.templ'), 'utf8');

class MockResultElement {
    constructor(html = '') {
        this.children = [];
        this.innerHTML = html;
    }

    get innerHTML() {
        return this.children.map(child => child.html).join('');
    }

    set innerHTML(html) {
        this.children = [];
        const spanPattern = /<span class="([^"]+)"[^>]*>([\s\S]*?)<\/span>/g;
        let lastIndex = 0;
        let match;
        while ((match = spanPattern.exec(html)) !== null) {
            this.addText(html.slice(lastIndex, match.index));
            const child = {
                type: 'span',
                className: match[1],
                value: match[2].replace(/<[^>]*>/g, ''),
                html: match[0],
                remove: () => {
                    const index = this.children.indexOf(child);
                    if (index !== -1) this.children.splice(index, 1);
                },
            };
            this.children.push(child);
            lastIndex = spanPattern.lastIndex;
        }
        this.addText(html.slice(lastIndex));
    }

    get textContent() {
        return this.children.map(child => child.value).join('');
    }

    set textContent(value) {
        this.children = [];
        this.addText(String(value));
    }

    addText(value) {
        if (value) this.children.push({ type: 'text', value, html: value });
    }

    querySelectorAll(selector) {
        const selectors = selector.split(',').map(value => value.trim().split('.').filter(Boolean));
        return this.children.filter(child => child.type === 'span' && selectors.some(classes =>
            classes.every(className => child.className.split(/\s+/).includes(className))
        ));
    }

    cloneNode() {
        return new MockResultElement(this.innerHTML);
    }

    setSourceText(value) {
        const source = this.children.find(child => child.type === 'text');
        assert.ok(source, 'result should have a source-text node');
        source.value = value;
        source.html = value;
    }
}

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

function loadTwinPrimeTransformer() {
    const runeToValueDeclaration = template.match(/const runeToValue = \{[\s\S]*?\n        \};/);
    assert.ok(runeToValueDeclaration, 'template is missing the rune value map');

    const functions = ['isPrime', 'getRuneValue', 'getRuneFromValue', 'getTwinPrimePartner', 'getTwinPrimeRune', 'replaceNextTwinPrimeRune'];
    const source = [runeToValueDeclaration[0], ...functions.map(extractFunction)].join('\n');
    const context = {};
    vm.runInNewContext(`${source}\nthis.calculator = { ${functions.join(', ')}, runeToValue };`, context);
    return context.calculator;
}

function loadRuneInspector(initialText = '') {
    const runeToValueDeclaration = template.match(/const runeToValue = \{[\s\S]*?\n        \};/);
    const runeToLetterDeclaration = template.match(/const runeToLetter = \{[\s\S]*?\n        \};/);
    assert.ok(runeToValueDeclaration, 'template is missing the rune value map');
    assert.ok(runeToLetterDeclaration, 'template is missing the rune letter map');

    const runesResult = new MockResultElement(initialText);
    const direction = { value: 'lower' };
    const inputArea = { value: '' };
    const conversionType = { value: 'to-latin' };
    const transformType = { value: 'atbash' };
    const reverseNone = { checked: false };
    const logs = [];
    const calculations = [];
    const functions = [
        'isPrime',
        'hasPrimeNeighbor',
        'isTwinPrime',
        'getRuneValue',
        'getRuneFromValue',
        'getTwinPrimePartner',
        'isRune',
        'getResultText',
        'inspectTwinPrimeRunes',
    ];
    const source = [runeToValueDeclaration[0], runeToLetterDeclaration[0], ...functions.map(extractFunction)].join('\n');
    const context = {
        document: {
            getElementById(id) {
                if (id === 'runes-result') return runesResult;
                if (id === 'twin-prime-direction') return direction;
                if (id === 'input-area') return inputArea;
                if (id === 'conversion-type') return conversionType;
                if (id === 'transform-type') return transformType;
                if (id === 'reverse-none') return reverseNone;
                assert.fail(`unexpected element id ${id}`);
            },
        },
        console: { log: message => logs.push(message) },
        triggerCalculation: () => calculations.push({
            input: inputArea.value,
            conversionType: conversionType.value,
            transformType: transformType.value,
            reverseNone: reverseNone.checked,
        }),
    };
    vm.runInNewContext(`${source}\nthis.calculator = { inspectTwinPrimeRunes };`, context);
    return {
        calculator: context.calculator,
        logs,
        calculations,
        inputArea,
        conversionType,
        transformType,
        reverseNone,
        setCurrentRunes(text) {
            runesResult.textContent = text;
        },
    };
}

function loadIocUpdater(runesHTML, runeglishHTML = '') {
    const runesResult = new MockResultElement(runesHTML);
    const runeglishResult = new MockResultElement(runeglishHTML);
    const functions = ['getResultText', 'getAlphabet', 'calcIOC', 'updateIocTexts'];
    const source = functions.map(extractFunction).join('\n');
    const context = {
        AlphabetType: { Latin: 0, Runeglish: 1, Rune: 2 },
        document: {
            getElementById(id) {
                if (id === 'runes-result') return runesResult;
                if (id === 'runeglish-result') return runeglishResult;
                assert.fail(`unexpected element id ${id}`);
            },
        },
    };
    vm.runInNewContext(`${source}\nthis.calculator = { getResultText, updateIocTexts };`, context);
    return { calculator: context.calculator, runesResult, runeglishResult };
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

test('twin-prime rune replacement offers both partners for value 5 and preserves nonmatches', () => {
    const calculator = loadTwinPrimeTransformer();

    assert.equal(calculator.getTwinPrimeRune('ᚦ', 'lower'), 'ᚢ', 'value 5 should map to value 3 when lower is selected');
    assert.equal(calculator.getTwinPrimeRune('ᚦ', 'higher'), 'ᚩ', 'value 5 should map to value 7 when higher is selected');
    assert.equal(calculator.getTwinPrimeRune('ᚢ', 'lower'), 'ᚦ', 'value 3 should use its only twin-prime partner, 5');
    assert.equal(calculator.getTwinPrimeRune('ᚩ', 'higher'), 'ᚦ', 'value 7 should use its only twin-prime partner, 5');
    assert.equal(calculator.getTwinPrimeRune('ᚠ', 'higher'), 'ᚠ', 'value 2 has no twin-prime partner');
    assert.equal(calculator.getTwinPrimeRune('x', 'higher'), 'x', 'non-rune characters should remain unchanged');
});

test('rune lookup from integer value resolves mapped runes and rejects unmapped values', () => {
    const calculator = loadTwinPrimeTransformer();

    for (const [rune, value] of Object.entries(calculator.runeToValue)) {
        assert.equal(calculator.getRuneFromValue(value), rune, `${value} should resolve to ${rune}`);
        assert.equal(calculator.getRuneValue(calculator.getRuneFromValue(value)), value, `${rune} should round-trip`);
    }

    for (const value of [0, 4, 5.5, '5', null]) {
        assert.equal(calculator.getRuneFromValue(value), undefined, `${String(value)} should not resolve to a rune`);
    }
});

test('twin-prime replacements advance one eligible rune at a time from left to right', () => {
    const calculator = loadTwinPrimeTransformer();

    const first = calculator.replaceNextTwinPrimeRune('ᚠᚦᚢ', 0, 'higher');
    assert.equal(first.text, 'ᚠᚩᚢ', 'the nonmatching first rune should stay unchanged and value 5 should become 7');
    assert.equal(first.nextIndex, 2);
    assert.equal(first.changed, true);

    const second = calculator.replaceNextTwinPrimeRune(first.text, first.nextIndex, 'higher');
    assert.equal(second.text, 'ᚠᚩᚦ', 'the next rune should be replaced on the next step');
    assert.equal(second.nextIndex, 3);
    assert.equal(second.changed, true);

    const finished = calculator.replaceNextTwinPrimeRune(second.text, second.nextIndex, 'higher');
    assert.equal(finished.text, second.text);
    assert.equal(finished.changed, false, 'the stepper should report when no more candidates remain');
});

test('Rune Calculator removes twin-prime stepper controls while keeping the inspector', () => {
    assert.match(template, /id="twin-prime-tab"[^>]*data-bs-target="#twin-prime-view-tab"/);
    assert.match(template, /id="twin-prime-direction"/);
    assert.match(template, /id="twin-prime-inspect-button"/);

    for (const id of ['twin-prime-next-button', 'twin-prime-reset-button', 'twin-prime-apply-button']) {
        assert.doesNotMatch(template, new RegExp(`id="${id}"`), `${id} should be removed`);
        assert.doesNotMatch(template, new RegExp(`getElementById\\('${id}'\\)`), `${id} should have no event handling`);
    }
});

test('Jingem Jangem logs rune values and non-runes', () => {
    assert.match(template, /id="twin-prime-inspect-button"[^>]*>Jingem Jangem<\/button>/);
    assert.match(template, /document\.getElementById\('twin-prime-inspect-button'\)\.addEventListener\('click', inspectTwinPrimeRunes\);/);

    const inspector = loadRuneInspector('ᚦ•x😀');
    inspector.calculator.inspectTwinPrimeRunes();

    assert.deepEqual(inspector.logs, [
        'ᚦ is a rune with value 5.',
        'ᚦ is a rune with value 5.',
    ]);
    assert.equal(inspector.inputArea.value, 'ᚢ•x😀', 'the processed array should be joined into the input');
    assert.deepEqual(inspector.calculations, [{
        input: 'ᚢ•x😀',
        conversionType: 'from-rune',
        transformType: 'none',
        reverseNone: true,
    }]);
});

test('Jingem Jangem handles empty and updated twin-prime text on repeated clicks', () => {
    const inspector = loadRuneInspector();

    inspector.calculator.inspectTwinPrimeRunes();
    assert.deepEqual(inspector.logs, [], 'empty text should not produce console output');
    assert.deepEqual(inspector.calculations, [{
        input: '',
        conversionType: 'from-rune',
        transformType: 'none',
        reverseNone: true,
    }], 'empty input should also be recalculated');

    inspector.setCurrentRunes('ᚢ');
    inspector.calculator.inspectTwinPrimeRunes();
    inspector.setCurrentRunes('xᚩ');
    inspector.calculator.inspectTwinPrimeRunes();

    assert.deepEqual(inspector.logs, [
        'ᚢ is a rune with value 3.',
        'ᚢ is a rune with value 3.',
        'ᚩ is a rune with value 7.',
        'ᚩ is a rune with value 7.',
    ]);
    assert.deepEqual(inspector.calculations.map(calculation => calculation.input), ['', 'ᚦ', 'xᚦ']);
    assert.equal(inspector.inputArea.value, 'xᚦ');
});

test('result text excludes IOC and reversibility annotations when IOC is rendered repeatedly', () => {
    const updater = loadIocUpdater(
        'ᚠᚢ<span class="ioc-text"> IOC: 0.035456</span><span class="number-indicator reversable"> ✓ Reversable</span>',
        'fu<span class="ioc-text"> IOC: 0.037039</span>'
    );

    assert.equal(updater.calculator.getResultText(updater.runesResult), 'ᚠᚢ');
    updater.calculator.updateIocTexts(true);
    updater.runesResult.setSourceText('ᚠᚠᚢ');
    updater.calculator.updateIocTexts(true);

    assert.equal(updater.calculator.getResultText(updater.runesResult), 'ᚠᚠᚢ');
    assert.equal((updater.runesResult.innerHTML.match(/IOC:/g) || []).length, 1);
    assert.ok(updater.runesResult.innerHTML.includes('IOC: 0.833333'));
    assert.ok(!updater.runesResult.innerHTML.includes('0.035456'));
    assert.ok(!updater.runesResult.innerHTML.includes('IOC: 1.000000'));
    assert.equal((updater.runeglishResult.innerHTML.match(/IOC:/g) || []).length, 1);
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