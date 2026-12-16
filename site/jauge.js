// The gauge: the period the strips cover. The strip keeps its cells (90, 45
// on a phone); each one stands for a slice of the period, coloured from the
// hour-by-hour measurements the page carries. Without this script the page
// shows its last 90 days, one cell a day. Nothing here reaches the network.
(() => {
    const jauge = document.querySelector('.jauge');
    const input = document.getElementById('periode');
    const dit = document.getElementById('periode-dit');
    const block = document.getElementById('mesures');
    if (!jauge || !input || !block) return;
    const data = JSON.parse(block.textContent);
    if (!data.sites || !data.sites.length) return;

    const HOUR = 3600e3;
    const history = data.sites[0].length; // hours, the current one included
    const end = data.start * 1000 + history * HOUR;

    // A week, a month, a quarter always; longer ones once the journal is
    // that old; and the whole of it when it is not one of them.
    const periods = [7, 30, 90].map((d) => ({ hours: d * 24, label: `${d} jours` }));
    for (const [d, label] of [[182, '6 mois'], [365, '1 an']]) {
        if (history > periods.at(-1).hours) periods.push({ hours: d * 24, label });
    }
    if (history > periods.at(-1).hours) {
        periods.push({ hours: history, label: "depuis l'ouverture" });
    }
    input.max = periods.length - 1;
    input.value = periods.findIndex((p) => p.hours === 90 * 24);

    const pct = (share) => (Math.floor(share * 10000) / 100).toFixed(2).replace('.', ',') + ' %';
    const plural = (n, word) => `${n} ${word}${n > 1 ? 's' : ''}`;
    // What one cell stands for: '2 h', '1 jour', '4 jours'.
    const slice = (hours) => hours < 23.5 ? `${Math.max(1, Math.round(hours))} h` : plural(Math.round(hours / 24), 'jour');
    // How long was measured: '3 heures mesurées', '12 jours mesurés'.
    const measuredFor = (hours) => hours < 48 ? `${plural(hours, 'heure')} mesurée${hours > 1 ? 's' : ''}` : `${plural(Math.round(hours / 24), 'jour')} mesurés`;
    const day = new Intl.DateTimeFormat('fr-FR', { timeZone: 'Europe/Paris', day: 'numeric', month: 'long', year: 'numeric' });
    const stamp = new Intl.DateTimeFormat('fr-FR', { timeZone: 'Europe/Paris', day: 'numeric', month: 'long', hour: '2-digit', minute: '2-digit' });
    const cellClass = (up, total) => !total ? 'vide' : up === total ? 'plein' : up / total >= 0.99 ? 'accroc' : 'panne';

    const show = () => {
        const period = periods[Number(input.value)];
        const hours = period.hours;
        const first = history - hours; // index of the period's first hour; negative before the opening
        let cells = 0;
        document.querySelectorAll('.site').forEach((site, s) => {
            const lis = [...site.querySelectorAll('.bande li')].filter((li) => getComputedStyle(li).display !== 'none');
            const n = lis.length;
            cells = n;
            const up = new Array(n).fill(0);
            const total = new Array(n).fill(0);
            let measured = 0;
            for (let h = Math.max(0, first); h < history; h++) {
                const [u, t] = data.sites[s][h];
                const c = Math.floor((h - first) * n / hours);
                up[c] += u;
                total[c] += t;
                if (t) measured++;
            }
            lis.forEach((li, c) => {
                const from = end - hours * HOUR + c * hours * HOUR / n;
                const to = from + hours * HOUR / n;
                const fmt = hours / n >= 24 ? day : stamp;
                li.className = cellClass(up[c], total[c]);
                li.title = `${fmt.formatRange(from, to - 1)} : ${total[c] ? `${up[c]} réponses sur ${total[c]}` : 'pas de mesure'}`;
            });
            const u = up.reduce((a, b) => a + b, 0);
            const t = total.reduce((a, b) => a + b, 0);
            const part = site.querySelector('.part');
            const b = document.createElement('b');
            b.textContent = t ? pct(u / t) : '—';
            part.replaceChildren(b, ` sur ${measuredFor(measured)}`);
            site.querySelector('.bande').setAttribute('aria-label', `${period.label}, en ${n} traits, du plus ancien au plus récent`);
        });
        dit.textContent = `${period.label} · un trait pour ${slice(hours / cells)}`;
    };

    jauge.hidden = false;
    input.addEventListener('input', show);
    matchMedia('(max-width: 40rem)').addEventListener('change', show);
    show();
})();
