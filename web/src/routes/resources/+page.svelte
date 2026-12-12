<script lang="ts">
	import { onMount } from 'svelte';
	import { api } from '#lib/api.ts';
	import { messageOf } from '#lib/errors.ts';
	import { bytes, changesSummary, noteSections, relativeTime, uptime } from '#lib/format.ts';
	import type { DeviceView, ResourcesView, TestVersion } from '#lib/types.ts';
	import Spinner from '#lib/components/Spinner.svelte';

	let view = $state<ResourcesView | null>(null);
	let error = $state('');
	let busy = $state(false);
	let device = $state<DeviceView | null>(null);
	let updating = $state(false);
	let updateMsg = $state('');
	let tests = $state<TestVersion[] | null>(null);
	let testsError = $state('');
	let loadingTests = $state(false);
	let autoOn = $state(false);
	let everyMinutes = $state('10');
	let savingAuto = $state(false);
	let autoMsg = $state('');

	async function load(check = false) {
		busy = true;
		try {
			const [r, d] = await Promise.all([api.resources(), api.device(check)]);
			view = r; device = d; error = '';
			if (d.updateSettings) { autoOn = d.updateSettings.auto; everyMinutes = String(d.updateSettings.minutes); }
		}
		catch (e) { error = messageOf(e); }
		finally { busy = false; }
	}

	async function update() {
		const to = device?.update?.latest ?? 'the newest version';
		if (!confirm(`Update Homelab to ${to}? It restarts, so the companion is away for about a minute. If the new version doesn't stay up, Homelab goes back on its own.`)) return;
		updating = true; updateMsg = '';
		try {
			const v = await api.updateHomelab();
			updateMsg = `Updating to ${v}. Homelab is restarting; this page comes back in about a minute.`;
			setTimeout(() => { updating = false; load(); }, 60_000);
		} catch (e) { updateMsg = messageOf(e); updating = false; }
	}

	async function saveAuto() {
		const minutes = Number(everyMinutes);
		if (!Number.isInteger(minutes) || minutes < 1 || minutes > 1440) { autoMsg = 'Check every 1 to 1440 minutes.'; return; }
		savingAuto = true; autoMsg = '';
		try {
			const s = await api.setUpdateSettings(autoOn, minutes);
			autoOn = s.auto; everyMinutes = String(s.minutes);
			autoMsg = 'Saved.';
		} catch (e) { autoMsg = messageOf(e); }
		finally { savingAuto = false; }
	}

	async function restartHomelab() {
		if (!confirm('Restart Homelab? The companion is away for about a minute. Your apps keep running.')) return;
		updating = true; updateMsg = '';
		try {
			await api.restartHomelab();
			restarting('Homelab is restarting; this page comes back in about a minute.');
		} catch (e) { updateMsg = messageOf(e); updating = false; }
	}

	// The page comes back once Homelab has restarted.
	function restarting(msg: string) {
		updateMsg = msg;
		setTimeout(() => { updating = false; tests = null; load(); }, 60_000);
	}

	async function showTests() {
		loadingTests = true; testsError = '';
		try { tests = await api.testVersions(); }
		catch (e) { testsError = messageOf(e); }
		finally { loadingTests = false; }
	}

	async function tryTest(t: TestVersion) {
		if (!confirm(`Try PR #${t.pr} (${t.title})? Homelab saves a copy of its data, then restarts on this test version. Your apps keep running. You can go back at any time.`)) return;
		updating = true; updateMsg = '';
		try {
			await api.tryTestVersion(t.version);
			restarting(`Switching to PR #${t.pr}. Homelab is restarting; this page comes back in about a minute.`);
		} catch (e) { updateMsg = messageOf(e); updating = false; }
	}

	async function endTest(keep: boolean) {
		const msg = keep
			? 'Keep this test version? Its data stays, and the saved copy from before the test is deleted. It stays until the next update.'
			: `Go back to ${device?.update?.testing?.from}? Homelab restarts and puts its data back as it was before the test. Changes made during the test are lost.`;
		if (!confirm(msg)) return;
		updating = true; updateMsg = '';
		try {
			const v = await api.endTest(keep);
			if (keep) { updateMsg = 'Kept the test version.'; updating = false; load(); }
			else restarting(`Going back to ${v}. Homelab is restarting; this page comes back in about a minute.`);
		} catch (e) { updateMsg = messageOf(e); updating = false; }
	}

	const unknown = (n: number | undefined) => n === undefined || n < 0;
	onMount(load);

	const pct = (used: number, total: number) => (total > 0 ? Math.round((used / total) * 100) : 0);
</script>

<svelte:head><title>Resources · Homelab</title></svelte:head>

<div class="page">
	<a class="back" href="/settings">← Settings</a>
	<div class="page-head">
		<div><h1>Resources</h1><p class="muted">What this computer and each app use right now, and how the device is doing.</p></div>
		<button class="btn small" type="button" disabled={busy} onclick={() => load(true)}>{busy ? 'Checking…' : 'Refresh'}</button>
	</div>
	{#if error}<p class="notice bad" role="alert">{error}</p>{/if}
	{#if !view && !error}<p class="muted loading"><Spinner /> Checking…</p>{/if}
	{#if view}
		{#each view.problems ?? [] as p}<p class="notice">{p}</p>{/each}
		{#if view.device}
			{@const d = view.device}
			<section class="card" aria-labelledby="device">
				<h2 id="device">This computer</h2>
				<div class="meter"><span>Processor</span><strong>{Math.round(d.cpuPercent)}%</strong><progress max="100" value={d.cpuPercent} aria-label="Processor use"></progress></div>
				<div class="meter"><span>Memory</span><strong>{bytes(d.memUsed)} of {bytes(d.memTotal)}</strong><progress max="100" value={pct(d.memUsed, d.memTotal)} aria-label="Memory use"></progress></div>
				<div class="meter" class:warn={pct(d.diskUsed, d.diskTotal) >= 85}><span>Disk</span><strong>{bytes(d.diskUsed)} of {bytes(d.diskTotal)} ({pct(d.diskUsed, d.diskTotal)}%)</strong><progress max="100" value={pct(d.diskUsed, d.diskTotal)} aria-label="Disk use"></progress></div>
				{#if pct(d.diskUsed, d.diskTotal) >= 85}<p class="notice">The disk is almost full. Homelab sends admins a notification above 85%.</p>{/if}
			</section>
		{/if}
		{#if device}
			{#each device.problems ?? [] as p}<p class="notice">{p}</p>{/each}
			{#if device.system}
				{@const s = device.system}
				<section class="card" aria-labelledby="sys">
					<h2 id="sys">Device{#if s.hostname}{' '}<span class="muted">({s.hostname})</span>{/if}</h2>
					<dl class="facts">
						{#if s.os}<dt>System</dt><dd>{s.os}</dd>{/if}
						<dt>Running for</dt><dd>{uptime(s.uptimeSeconds)}</dd>
						{#if s.temperatureC}<dt>Temperature</dt><dd class:bad={s.temperatureC >= 85}>{Math.round(s.temperatureC)} °C</dd>{/if}
						<dt>OS updates</dt>
						<dd>
							{#if unknown(s.updatesPending)}<span class="muted">Not known on this computer</span>
							{:else if s.updatesPending === 0}Up to date
							{:else}{s.updatesPending} waiting{#if s.securityPending > 0}, {s.securityPending} for security (installed on their own each day){/if}{/if}
						</dd>
					</dl>
					{#if s.rebootRequired}<p class="notice">An update needs a restart of the device. Run <code>sudo reboot</code> on it when it suits you; apps come back on their own.</p>{/if}
					{#each s.disks as d (d.mount)}
						<div class="meter" class:warn={pct(d.used, d.total) >= 85 || d.health === 'failing'}>
							<span>Disk {d.mount}{#if d.health === 'ok'} <span class="chip">healthy</span>{:else if d.health === 'failing'} <span class="chip bad">failing</span>{/if}</span>
							<strong>{bytes(d.used)} of {bytes(d.total)} ({pct(d.used, d.total)}%)</strong>
							<progress max="100" value={pct(d.used, d.total)} aria-label="Disk {d.mount} use"></progress>
						</div>
						{#if d.health === 'failing'}<p class="notice bad">The disk at {d.mount} reports it is failing. Copy anything important off it soon.</p>{/if}
					{/each}
				</section>
			{/if}
			{#if device.update}
				{@const u = device.update}
				<section class="card" aria-labelledby="hl">
					<h2 id="hl">Homelab</h2>
					<dl class="facts">
						<dt>Version</dt><dd>{u.current}</dd>
						{#if u.latest}<dt>Newest</dt><dd>{u.latest}{#if u.checkedAt}{' '}<span class="muted">(checked {relativeTime(u.checkedAt)})</span>{/if}</dd>{/if}
					</dl>
					{#if u.lastResult}<p class="muted">{u.lastResult}</p>{/if}
					{#if u.note}<p class="muted">{u.note}</p>{/if}
					{#if u.testing}
						{@const t = u.testing}
						<p class="notice">Testing <strong>PR #{t.pr}</strong> ({t.title}) since {relativeTime(t.at)}. Homelab's data from before the test is saved.</p>
						<div class="actions">
							<button class="btn primary" type="button" disabled={updating} onclick={() => endTest(false)}>Go back to {t.from}</button>
							<button class="btn" type="button" disabled={updating} onclick={() => endTest(true)}>Keep this version</button>
						</div>
					{/if}
					{#if u.managed && u.available}
						<button class="btn" type="button" disabled={updating} onclick={update}>{updating ? 'Updating…' : `Update to ${u.latest}${changesSummary(u.changes) ? ': ' + changesSummary(u.changes) : ''}`}</button>
						{#if u.changes?.notes}
							<div class="notes">
								{#each noteSections(u.changes.notes) as sec (sec.title)}
									<h3>{sec.title}</h3>
									<ul>{#each sec.items as item}<li>{item}</li>{/each}</ul>
								{/each}
							</div>
						{/if}
					{:else if u.managed && !u.testing}<p class="muted">Homelab is up to date.</p>{/if}
					{#if u.managed && device.updateSettings}
						<div class="auto">
							<label class="check"><input type="checkbox" bind:checked={autoOn} onchange={saveAuto} disabled={savingAuto} /> Update by itself</label>
							<label class="every">Check every <input type="number" min="1" max="1440" step="1" inputmode="numeric" bind:value={everyMinutes} onchange={saveAuto} disabled={savingAuto} aria-label="Minutes between checks" /> minutes</label>
							<p class="muted">Homelab looks for a new version this often. When this is on, it installs the new version on its own. If the new version doesn't stay up, Homelab goes back.</p>
							{#if device.updateSettings.note}<p class="muted">{device.updateSettings.note}</p>{/if}
							{#if autoMsg}<p class="muted" role="status">{autoMsg}</p>{/if}
						</div>
					{/if}
					{#if device.canRestart}
						<button class="btn" type="button" disabled={updating} onclick={restartHomelab}>Restart Homelab</button>
					{/if}
					{#if updateMsg}<p class="notice" role="status">{updateMsg}</p>{/if}
					{#if u.managed && !u.testing}
						<details class="tests" ontoggle={(e) => { if ((e.currentTarget as HTMLDetailsElement).open && tests === null) showTests(); }}>
							<summary>Test versions</summary>
							<p class="muted">Each open pull request gets its own build. Try one here; Homelab saves its data first, and you can go back.</p>
							{#if loadingTests}<p class="muted">Looking on GitHub…</p>
							{:else if testsError}<p class="notice bad">{testsError}</p>
							{:else if tests && tests.length === 0}<p class="muted">No pull request has a test version right now.</p>
							{:else if tests}
								<ul>
									{#each tests as t (t.version)}
										<li><span><strong>PR #{t.pr}</strong> {t.title}</span><button class="btn small" type="button" disabled={updating} onclick={() => tryTest(t)}>Try</button></li>
									{/each}
								</ul>
							{/if}
						</details>
					{/if}
				</section>
			{/if}
		{/if}
		<section class="card" aria-labelledby="apps">
			<h2 id="apps">Apps</h2>
			{#if view.apps.length === 0}<p class="muted">No app is running.</p>{:else}
				<table>
					<thead><tr><th scope="col">App</th><th scope="col">Processor</th><th scope="col">Memory</th></tr></thead>
					<tbody>
						{#each view.apps as a (a.app + a.env)}
							<tr><td><a href="/apps/{a.app}">{a.name}</a>{#if a.env !== 'prod'} <span class="chip">{a.env}</span>{/if}</td><td>{a.cpuPercent.toFixed(1)}%</td><td>{bytes(a.memUsed)}</td></tr>
						{/each}
					</tbody>
				</table>
			{/if}
		</section>
	{/if}
</div>

<style>
	.page-head p { margin: 0.35rem 0 0; }
	.loading { display: flex; align-items: center; gap: 0.5rem; }
	.card + .card, .notice + .card { margin-top: 1rem; }
	h2 { font-size: 1.05rem; margin: 0 0 0.6rem; }
	.meter { display: grid; grid-template-columns: 1fr auto; gap: 0.2rem 0.75rem; margin: 0 0 0.8rem; }
	.meter progress { grid-column: 1 / -1; width: 100%; height: 8px; }
	.meter.warn progress { color: var(--bad); }
	table { width: 100%; border-collapse: collapse; }
	th, td { text-align: left; padding: 0.45rem 0.25rem; border-bottom: 1px solid var(--border); }
	th { font-size: 0.85rem; color: var(--muted); font-weight: 600; }
	td:not(:first-child), th:not(:first-child) { text-align: right; white-space: nowrap; }
	.facts { display: grid; grid-template-columns: auto 1fr; gap: 0.35rem 1rem; margin: 0 0 0.9rem; }
	.facts dt { color: var(--muted); }
	.facts dd { margin: 0; }
	.facts dd.bad { color: var(--bad-border); font-weight: 600; }
	.chip.bad { border-color: var(--bad-border); color: var(--bad-border); }
	section .btn { margin-top: 0.25rem; }
	section .notice { margin: 0 0 0.8rem; }
	.actions { display: flex; flex-wrap: wrap; gap: 0.5rem; margin: 0 0 0.8rem; }
	.notes h3 { margin: 0.75rem 0 0.25rem; font-size: 1rem; }
	.notes ul { margin: 0; padding-left: 1.25rem; }
	.auto { margin: 0.9rem 0; display: flex; flex-wrap: wrap; align-items: center; gap: 0.5rem 1.25rem; }
	.auto p { flex-basis: 100%; margin: 0; }
	.auto .check, .auto .every { display: inline-flex; align-items: center; gap: 0.4rem; }
	.auto input[type='number'] { width: 5rem; }
	.tests { margin-top: 1rem; }
	.tests summary { cursor: pointer; font-weight: 600; }
	.tests ul { list-style: none; padding: 0; margin: 0.5rem 0 0; }
	.tests li { display: flex; justify-content: space-between; align-items: center; gap: 0.75rem; padding: 0.45rem 0; border-bottom: 1px solid var(--border); }
</style>
