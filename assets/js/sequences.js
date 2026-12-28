(function () {
    'use strict';

    const sequenceInfo = {
        primes: {
            name: 'Prime numbers',
            definition: 'The nth prime number, starting at index 1: 2, 3, 5, 7, ...',
            startIndex: 1,
        },
        fibonacci: {
            name: 'Fibonacci numbers',
            definition: 'F₀ = 0, F₁ = 1, and Fₙ = Fₙ₋₁ + Fₙ₋₂.',
            startIndex: 0,
        },
        lucas: {
            name: 'Lucas numbers',
            definition: 'L₀ = 2, L₁ = 1, and Lₙ = Lₙ₋₁ + Lₙ₋₂.',
            startIndex: 0,
        },
        triangular: {
            name: 'Triangular numbers',
            definition: 'Tₙ = n(n + 1) / 2, starting at n = 1.',
            startIndex: 1,
        },
        squares: {
            name: 'Square numbers',
            definition: 'n², starting at n = 1.',
            startIndex: 1,
        },
        cubes: {
            name: 'Cube numbers',
            definition: 'n³, starting at n = 1.',
            startIndex: 1,
        },
        'powers-of-two': {
            name: 'Powers of two',
            definition: '2ⁿ, starting at n = 0.',
            startIndex: 0,
        },
        factorials: {
            name: 'Factorials',
            definition: 'n!, starting at 0! = 1.',
            startIndex: 0,
        },
        pell: {
            name: 'Pell numbers',
            definition: 'P₀ = 0, P₁ = 1, and Pₙ = 2Pₙ₋₁ + Pₙ₋₂.',
            startIndex: 0,
        },
    };

    function generatePrimes(count) {
        const limit = count < 6
            ? 15
            : Math.ceil(count * (Math.log(count) + Math.log(Math.log(count))) + 3);
        const composite = new Uint8Array(limit + 1);
        const primes = [];

        for (let candidate = 2; candidate <= limit; candidate++) {
            if (composite[candidate] !== 0) continue;
            primes.push(candidate);
            if (candidate * candidate <= limit) {
                for (let multiple = candidate * candidate; multiple <= limit; multiple += candidate) {
                    composite[multiple] = 1;
                }
            }
        }

        return primes.slice(0, count).map(String);
    }

    function generateSequence(type, count) {
        if (!Object.prototype.hasOwnProperty.call(sequenceInfo, type)) {
            throw new RangeError('Choose a supported sequence.');
        }
        if (!Number.isInteger(count) || count < 1 || count > 500) {
            throw new RangeError('Enter a whole number of terms from 1 to 500.');
        }
        if (type === 'primes') return generatePrimes(count);

        const values = [];
        let current;
        let next;

        switch (type) {
            case 'fibonacci':
                current = 0n;
                next = 1n;
                for (let index = 0; index < count; index++) {
                    values.push(current.toString());
                    [current, next] = [next, current + next];
                }
                break;
            case 'lucas':
                current = 2n;
                next = 1n;
                for (let index = 0; index < count; index++) {
                    values.push(current.toString());
                    [current, next] = [next, current + next];
                }
                break;
            case 'triangular':
                for (let index = 1; index <= count; index++) {
                    const n = BigInt(index);
                    values.push((n * (n + 1n) / 2n).toString());
                }
                break;
            case 'squares':
                for (let index = 1; index <= count; index++) {
                    const n = BigInt(index);
                    values.push((n * n).toString());
                }
                break;
            case 'cubes':
                for (let index = 1; index <= count; index++) {
                    const n = BigInt(index);
                    values.push((n * n * n).toString());
                }
                break;
            case 'powers-of-two':
                current = 1n;
                for (let index = 0; index < count; index++) {
                    values.push(current.toString());
                    current *= 2n;
                }
                break;
            case 'factorials':
                current = 1n;
                values.push(current.toString());
                for (let index = 1; index < count; index++) {
                    current *= BigInt(index);
                    values.push(current.toString());
                }
                break;
            case 'pell':
                current = 0n;
                next = 1n;
                for (let index = 0; index < count; index++) {
                    values.push(current.toString());
                    [current, next] = [next, 2n * next + current];
                }
                break;
        }

        return values;
    }

    function getSequenceInfo(type) {
        return sequenceInfo[type];
    }

    if (typeof module !== 'undefined' && module.exports) {
        module.exports = { generateSequence, getSequenceInfo };
    }

    if (typeof document !== 'undefined') {
        const form = document.getElementById('sequenceForm');
        if (form) {
            const typeInput = document.getElementById('sequenceType');
            const countInput = document.getElementById('sequenceCount');
            const error = document.getElementById('sequenceError');
            const results = document.getElementById('sequenceResults');
            const name = document.getElementById('sequenceName');
            const definition = document.getElementById('sequenceDefinition');
            const terms = document.getElementById('sequenceTerms');

            form.addEventListener('submit', function (event) {
                event.preventDefault();
                error.style.display = 'none';
                results.style.display = 'none';
                terms.replaceChildren();

                try {
                    const type = typeInput.value;
                    const values = generateSequence(type, Number(countInput.value));
                    const info = getSequenceInfo(type);
                    name.textContent = info.name;
                    definition.textContent = info.definition;

                    const rows = document.createDocumentFragment();
                    values.forEach(function (value, index) {
                        const row = document.createElement('tr');
                        const rowIndex = document.createElement('th');
                        const rowValue = document.createElement('td');
                        rowIndex.scope = 'row';
                        rowIndex.textContent = String(info.startIndex + index);
                        rowValue.textContent = value;
                        row.appendChild(rowIndex);
                        row.appendChild(rowValue);
                        rows.appendChild(row);
                    });
                    terms.appendChild(rows);
                    results.style.display = 'block';
                } catch (generationError) {
                    error.textContent = generationError.message;
                    error.style.display = 'block';
                }
            });
        }
    }
}());