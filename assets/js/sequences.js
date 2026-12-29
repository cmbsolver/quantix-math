(function () {
    'use strict';

    const sequenceInfo = {
        primes: {
            name: 'Prime numbers',
            definition: 'Prime numbers in ascending order: 2, 3, 5, 7, ...',
        },
        fibonacci: {
            name: 'Fibonacci numbers',
            definition: 'F₀ = 0, F₁ = 1, and Fₙ = Fₙ₋₁ + Fₙ₋₂.',
        },
        lucas: {
            name: 'Lucas numbers',
            definition: 'L₀ = 2, L₁ = 1, and Lₙ = Lₙ₋₁ + Lₙ₋₂.',
        },
        triangular: {
            name: 'Triangular numbers',
            definition: 'Tₙ = n(n + 1) / 2, starting at n = 1.',
        },
        squares: {
            name: 'Square numbers',
            definition: 'n², starting at n = 1.',
        },
        cubes: {
            name: 'Cube numbers',
            definition: 'n³, starting at n = 1.',
        },
        'powers-of-two': {
            name: 'Powers of two',
            definition: '2ⁿ, starting at n = 0.',
        },
        factorials: {
            name: 'Factorials',
            definition: 'n!, starting at 0! = 1.',
        },
        pell: {
            name: 'Pell numbers',
            definition: 'P₀ = 0, P₁ = 1, and Pₙ = 2Pₙ₋₁ + Pₙ₋₂.',
        },
    };

    function getSequenceInfo(type) {
        return sequenceInfo[type];
    }

    function buildSequenceURL({ type, count, index, indexBase }) {
        const parameters = new URLSearchParams({ type, indexBase: String(indexBase) });
        if (index === undefined || index === null) {
            parameters.set('count', String(count));
        } else {
            parameters.set('index', String(index));
        }
        return `/api/sequences?${parameters.toString()}`;
    }

    async function requestSequence(parameters, fetchImpl = globalThis.fetch) {
        const response = await fetchImpl(buildSequenceURL(parameters));
        if (!response.ok) {
            const message = await response.text();
            throw new Error(message || `Sequence request failed (${response.status}).`);
        }
        return response.json();
    }

    if (typeof module !== 'undefined' && module.exports) {
        module.exports = { buildSequenceURL, getSequenceInfo, requestSequence };
    }

    if (typeof document !== 'undefined') {
        const form = document.getElementById('sequenceForm');
        if (form) {
            const typeInput = document.getElementById('sequenceType');
            const modeInput = document.getElementById('sequenceMode');
            const indexBaseInput = document.getElementById('sequenceIndexBase');
            const countGroup = document.getElementById('sequenceCountGroup');
            const indexGroup = document.getElementById('sequenceIndexGroup');
            const countInput = document.getElementById('sequenceCount');
            const indexInput = document.getElementById('sequenceIndex');
            const submitButton = document.getElementById('sequenceSubmit');
            const error = document.getElementById('sequenceError');
            const results = document.getElementById('sequenceResults');
            const name = document.getElementById('sequenceName');
            const definition = document.getElementById('sequenceDefinition');
            const terms = document.getElementById('sequenceTerms');
            let latestRequest = 0;

            function updateFormMode() {
                const lookup = modeInput.value === 'lookup';
                const base = Number(indexBaseInput.value);
                countGroup.style.display = lookup ? 'none' : '';
                indexGroup.style.display = lookup ? '' : 'none';
                countInput.disabled = lookup;
                countInput.required = !lookup;
                indexInput.disabled = !lookup;
                indexInput.required = lookup;
                indexInput.min = String(base);
                indexInput.max = String(base + 10000);
                if (Number(indexInput.value) < base) indexInput.value = String(base);
                submitButton.textContent = lookup ? 'Look up' : 'Generate';
            }

            modeInput.addEventListener('change', updateFormMode);
            indexBaseInput.addEventListener('change', updateFormMode);
            updateFormMode();

            form.addEventListener('submit', async function (event) {
                event.preventDefault();
                const requestId = ++latestRequest;
                error.style.display = 'none';
                results.style.display = 'none';
                terms.replaceChildren();

                try {
                    const type = typeInput.value;
                    const isLookup = modeInput.value === 'lookup';
                    const response = await requestSequence({
                        type,
                        count: isLookup ? undefined : countInput.value,
                        index: isLookup ? indexInput.value : undefined,
                        indexBase: Number(indexBaseInput.value),
                    });
                    if (requestId !== latestRequest) return;
                    const info = getSequenceInfo(type);
                    name.textContent = info.name;
                    definition.textContent = info.definition;

                    const rows = document.createDocumentFragment();
                    response.terms.forEach(function (term) {
                        const row = document.createElement('tr');
                        const rowIndex = document.createElement('th');
                        const rowValue = document.createElement('td');
                        rowIndex.scope = 'row';
                        rowIndex.textContent = String(term.index);
                        rowValue.textContent = term.value;
                        row.appendChild(rowIndex);
                        row.appendChild(rowValue);
                        rows.appendChild(row);
                    });
                    terms.appendChild(rows);
                    results.style.display = 'block';
                } catch (requestError) {
                    if (requestId !== latestRequest) return;
                    error.textContent = requestError.message;
                    error.style.display = 'block';
                }
            });
        }
    }
}());