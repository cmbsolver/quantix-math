(function(global) {
    'use strict';

    function openPrintWindow() {
        return global.open('', '_blank');
    }

    function selectedText(root, selector) {
        const control = root.querySelector(selector);
        if (!control) return '';
        if (control.tagName === 'SELECT') {
            return control.selectedOptions.length ? control.selectedOptions[0].textContent : '';
        }
        return control.value || '';
    }

    function addSummaryValue(document, list, label, value) {
        const row = document.createElement('div');
        row.className = 'pdf-summary-row';

        const heading = document.createElement('dt');
        heading.textContent = label;
        const content = document.createElement('dd');
        content.textContent = value;

        row.append(heading, content);
        list.appendChild(row);
    }

    function preserveRenderedColors(source, report) {
        const selector = '.gp-word-box, [class*="gp-line-sum-"], .number-indicator, .badge';
        const sourceElements = source.querySelectorAll(selector);
        const reportElements = report.querySelectorAll(selector);

        sourceElements.forEach((element, index) => {
            const target = reportElements[index];
            if (!target) return;
            const style = global.getComputedStyle(element);
            ['backgroundColor', 'backgroundImage', 'color', 'textShadow', 'borderColor'].forEach(property => {
                const value = style[property];
                if (value) target.style[property] = value;
            });
        });
    }

    function renderPrimeSelections(primeFilter, refreshPrimeView, renderSelection) {
        const selectedValue = primeFilter.value;
        const options = Array.from(primeFilter.options, option => ({
            value: option.value,
            label: option.textContent.trim()
        }));

        try {
            options.forEach(option => {
                primeFilter.value = option.value;
                refreshPrimeView(option.value);
                renderSelection(option);
            });
        } finally {
            primeFilter.value = selectedValue;
            refreshPrimeView(selectedValue);
        }
    }

    function copyControlValues(source, target) {
        const sourceControls = source.querySelectorAll('textarea, input, select');
        const targetControls = target.querySelectorAll('textarea, input, select');

        sourceControls.forEach((control, index) => {
            const targetControl = targetControls[index];
            if (!targetControl) return;
            if (control.type === 'checkbox' || control.type === 'radio') {
                targetControl.checked = control.checked;
            } else {
                targetControl.value = control.value;
            }
        });
    }

    function controlText(control) {
        if (control.tagName === 'SELECT') {
            return control.selectedOptions.length ? control.selectedOptions[0].textContent.trim() : '';
        }
        if ((control.type === 'checkbox' || control.type === 'radio') && !control.checked) return '';
        return control.value || '';
    }

    function appendResultSection(document, report, title, sourcePane) {
        const section = document.createElement('section');
        section.className = 'pdf-section';
        const sectionTitle = document.createElement('h2');
        sectionTitle.className = 'pdf-section-title';
        sectionTitle.textContent = title;
        const content = sourcePane.cloneNode(true);
        copyControlValues(sourcePane, content);
        content.classList.remove('tab-pane', 'fade', 'show', 'active');
        content.classList.add('pdf-panel-content');
        content.removeAttribute('role');
        preserveRenderedColors(sourcePane, content);
        section.append(sectionTitle, content);
        report.appendChild(section);
    }

    function copyStyles(document, printWindow) {
        const stylesheetLoads = Array.from(global.document.querySelectorAll('link[rel~="stylesheet"]')).map(source => {
            const link = document.createElement('link');
            link.rel = 'stylesheet';
            link.href = source.href;
            const loaded = new Promise((resolve, reject) => {
                link.onload = resolve;
                link.onerror = () => reject(new Error('A stylesheet could not be loaded for printing.'));
            });
            document.head.appendChild(link);
            return loaded;
        });

        global.document.querySelectorAll('style').forEach(source => {
            document.head.appendChild(source.cloneNode(true));
        });

        const printStyles = document.createElement('style');
        printStyles.textContent = `
            @page { margin: 12mm; }
            html, body { height: auto !important; min-height: 0 !important; background: #fff !important; color: #212529 !important; }
            body { display: block !important; margin: 0; }
            #runecalc-container { max-width: none; margin: 0; padding: 0; border-radius: 0; box-shadow: none; background: #fff !important; color: #212529 !important; }
            .pdf-report-title { margin: 0 0 1rem; }
            .pdf-summary { margin: 0 0 1.5rem; padding: 1rem; border: 1px solid #dee2e6; border-radius: .25rem; }
            .pdf-summary-input { margin: .25rem 0 1rem; padding: .5rem; white-space: pre-wrap; overflow-wrap: anywhere; background: #f8f9fa; }
            .pdf-summary-values { margin: 0; }
            .pdf-summary-row { display: flex; gap: .75rem; margin: .25rem 0; }
            .pdf-summary-row dt { min-width: 8rem; }
            .pdf-summary-row dd { margin: 0; overflow-wrap: anywhere; }
            .pdf-section { margin: 1.5rem 0; }
            .pdf-section + .pdf-section { break-before: page; page-break-before: always; }
            .pdf-section-title { margin: 0 0 .75rem; padding-bottom: .35rem; border-bottom: 1px solid #adb5bd; break-after: avoid; page-break-after: avoid; }
            .pdf-panel-content { display: block !important; opacity: 1 !important; visibility: visible !important; }
            .tab-content { padding: 0; border: 0; background: #fff !important; }
            .expandable-content, .expandable-content:not(.show) { display: block !important; height: auto !important; visibility: visible !important; }
            .table-responsive { overflow: visible !important; }
            .gp-line, .gp-word-box, .result-row { break-inside: avoid; page-break-inside: avoid; }
            .gp-lines-container, .result-content, .rune-result-content { overflow: visible !important; }
            .gp-word-box, .gp-line-sum-nonprime, .gp-line-sum-prime, .gp-line-sum-emirp, .gp-line-sum-circular-prime, .gp-line-sum-semi-prime, .gp-line-sum-palindromic-prime, .gp-line-sum-mersenne-prime, .gp-line-sum-sophie-germain-prime, .gp-line-sum-multi-color, .number-indicator, .badge { -webkit-print-color-adjust: exact !important; print-color-adjust: exact !important; }
            @media print {
                *, *::before, *::after { -webkit-print-color-adjust: exact !important; print-color-adjust: exact !important; }
                .pdf-section-title { break-after: avoid-page; }
            }
        `;
        document.head.appendChild(printStyles);

        return Promise.all(stylesheetLoads).then(() => {
            if (printWindow.document.fonts && printWindow.document.fonts.ready) {
                return printWindow.document.fonts.ready;
            }
        });
    }

    function writeReport(printWindow, source, refreshPrimeView) {
        const document = printWindow.document;
        document.open();
        document.write('<!doctype html><html lang="en" data-bs-theme="light"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Rune Calculator Report</title></head><body></body></html>');
        document.close();

        const report = document.createElement('main');
        report.id = 'runecalc-container';
        report.className = 'container';

        const title = document.createElement('h1');
        title.className = 'pdf-report-title';
        title.textContent = 'Rune Calculator Report';
        report.appendChild(title);

        const summary = document.createElement('section');
        summary.className = 'pdf-summary';
        const inputTitle = document.createElement('h2');
        inputTitle.textContent = 'Input';
        const input = document.createElement('pre');
        input.className = 'pdf-summary-input';
        input.textContent = source.querySelector('#input-area').value;
        const values = document.createElement('dl');
        values.className = 'pdf-summary-values';
        addSummaryValue(document, values, 'Conversion', selectedText(source, '#conversion-type'));
        addSummaryValue(document, values, 'Transform', selectedText(source, '#transform-type'));
        const reverse = source.querySelector('input[name="reverse-option"]:checked');
        const reverseLabel = reverse ? source.querySelector(`label[for="${reverse.id}"]`) : null;
        addSummaryValue(document, values, 'Reverse', reverseLabel ? reverseLabel.textContent : '');
        summary.append(inputTitle, input, values);
        report.appendChild(summary);

        const sourceTabs = source.querySelector('#runeTabs');
        const sourcePanes = source.querySelectorAll('#runeTabsContent > .tab-pane');
        sourcePanes.forEach(pane => {
            const tab = sourceTabs.querySelector(`[data-bs-target="#${pane.id}"]`);
            const tabTitle = tab ? tab.textContent.trim() : 'Results';
            const primeFilter = pane.querySelector('#prime-filter');

            if (!primeFilter) {
                appendResultSection(document, report, tabTitle, pane);
                return;
            }
            if (typeof refreshPrimeView !== 'function') {
                throw new Error('The prime view cannot be refreshed for each highlight selection.');
            }

            renderPrimeSelections(primeFilter, refreshPrimeView, option => {
                appendResultSection(document, report, `${tabTitle} — ${option.label}`, pane);
            });
        });

        report.querySelectorAll('textarea, input, select').forEach(control => {
            const value = document.createElement('span');
            value.className = 'pdf-control-value';
            value.textContent = controlText(control);
            control.replaceWith(value);
        });
        report.querySelectorAll('.expandable-content').forEach(content => {
            content.classList.add('show');
            content.style.display = 'block';
        });
        report.querySelectorAll('button, .copy-button, .expand-button').forEach(button => button.remove());

        document.body.appendChild(report);
        return copyStyles(document, printWindow);
    }

    function print(printWindow) {
        printWindow.focus();
        printWindow.print();
    }

    global.RuneCalcPDFExport = Object.freeze({ openPrintWindow, writeReport, print, renderPrimeSelections });
})(window);