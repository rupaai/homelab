<script lang="ts">
	import { api } from '#lib/api.ts';
	import { messageOf } from '#lib/errors.ts';
	import { DEFAULT_PROD_WAIT, MAX_PROD_WAIT, parseWaitMinutes, promotionHelp, promotionLabel, waitText } from '#lib/format.ts';
	import type { AppView, PromotionMode } from '#lib/types.ts';
	import Sheet from './Sheet.svelte';

	let { app, mode, onclose, ondone }: { app: AppView; mode: PromotionMode; onclose: () => void; ondone: () => void } = $props();

	let error = $state('');
	let sending = $state(false);
	// svelte-ignore state_referenced_locally
	let minutesText = $state<string | number>(String(app.prodWaitMinutes ?? DEFAULT_PROD_WAIT));
	const minutes = $derived(parseWaitMinutes(minutesText));
	const straight = $derived(mode === 'straight-to-prod');

	const happens = $derived(
		straight
			? `New builds that pass skip dev. After ${minutes === 0 ? 'no wait' : minutes === null ? 'the wait you choose' : `${waitText(minutes)} of waiting`}, Homelab puts them live in prod. If prod has trouble in the 10 minutes after, Homelab puts the earlier version back.`
			: mode === 'manual'
			? `Homelab will stop deploying and promoting ${app.name} by itself. Builds wait until you deploy them.`
			: mode === 'auto-dev'
				? `New builds that pass will go to dev by themselves. Nothing goes to prod until you promote it.`
				: `New builds will go to dev by themselves. Then, once dev has stayed healthy for ${app.promoteAfter || 'a while'} and its smoke test passes, Homelab promotes them to prod without asking. If prod has trouble in the 10 minutes after, Homelab puts the earlier version back.`
	);

	async function confirm() {
		if (straight && minutes === null) {
			error = `Enter a whole number of minutes from 0 to ${MAX_PROD_WAIT}.`;
			return;
		}
		sending = true;
		error = '';
		try {
			await api.setPromotion(app.id, mode, straight ? (minutes ?? undefined) : undefined);
			ondone();
		} catch (e) {
			error = messageOf(e);
			sending = false;
		}
	}
</script>

<Sheet title="Change to {promotionLabel(mode)}" {onclose}>
	{#snippet children()}
		<p>{happens}</p>
		<p class="muted small">{promotionHelp(mode, app.promoteAfter, minutes ?? DEFAULT_PROD_WAIT)}</p>
		{#if straight}
			<label class="minutes">
				<span>Minutes before a new build goes live in prod</span>
				<input type="number" inputmode="numeric" min="0" max={MAX_PROD_WAIT} step="1" bind:value={minutesText} />
				<span class="muted small">0 means right away.</span>
			</label>
		{/if}
		{#if error}<p class="notice bad" role="alert">{error}</p>{/if}
	{/snippet}
	{#snippet footer()}
		<button class="btn" type="button" onclick={onclose}>Cancel</button>
		<button class="btn primary" type="button" onclick={confirm} disabled={sending}>{sending ? 'Saving…' : `Use ${promotionLabel(mode)}`}</button>
	{/snippet}
</Sheet>

<style>
	.minutes {
		display: grid;
		gap: 0.35rem;
		margin-top: 0.75rem;
	}
	.minutes input {
		width: 8rem;
		padding: 0.5rem 0.65rem;
		border-radius: 8px;
		border: 1px solid var(--border-strong);
		background: transparent;
		color: inherit;
		font: inherit;
	}
</style>
