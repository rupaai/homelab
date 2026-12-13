import { describe, expect, it } from 'vitest';
import { parseWaitMinutes, promotionLabel, waitText, appAddress, appInitial, bytes, changesSummary, countdown, promotionHelp, deployedLabel, healthLabel, healthSentence, isProblemAction, noteLines, noteSections, promoteTitle, relativeTime, releaseName, uptime } from './format';

const now = Date.parse('2026-10-14T12:00:00Z');
const ago = (ms: number) => new Date(now - ms).toISOString();
const MIN = 60_000;

describe('relativeTime', () => {
	it('says just now for the last moments', () => expect(relativeTime(ago(10_000), now)).toBe('just now'));
	it('uses minutes', () => expect(relativeTime(ago(5 * MIN), now)).toBe('5 min ago'));
	it('uses hours', () => {
		expect(relativeTime(ago(60 * MIN), now)).toBe('1 hour ago');
		expect(relativeTime(ago(3 * 60 * MIN), now)).toBe('3 hours ago');
	});
	it('uses yesterday and days', () => {
		expect(relativeTime(ago(26 * 60 * MIN), now)).toBe('yesterday');
		expect(relativeTime(ago(4 * 24 * 60 * MIN), now)).toBe('4 days ago');
	});
	it('falls back to a date for old times', () => expect(relativeTime(ago(60 * 24 * 60 * MIN), now)).toMatch(/2026/));
	it('copes with missing or bad input', () => {
		expect(relativeTime(null, now)).toBe('');
		expect(relativeTime('nonsense', now)).toBe('');
	});
});

describe('health words', () => {
	it('labels each health', () => {
		expect(healthLabel('healthy')).toBe('Healthy');
		expect(healthLabel('degraded')).toBe('Having problems');
		expect(healthLabel('down')).toBe('Down');
		expect(healthLabel('unknown')).toBe('Not checked yet');
		expect(healthLabel('something-new')).toBe('Not checked yet');
	});
	it('writes plain sentences', () => {
		expect(healthSentence('Movie Night', 'down')).toBe('Movie Night is down');
		expect(healthSentence('Movie Night', 'healthy')).toBe('Movie Night is running fine');
	});
});

describe('small helpers', () => {
	it('names deploy kinds', () => {
		expect(deployedLabel('promote')).toBe('Promoted');
		expect(deployedLabel('rollback')).toBe('Rolled back');
		expect(deployedLabel('deploy')).toBe('Deployed');
	});
	it('spots problem events', () => {
		expect(isProblemAction('promote.failed')).toBe(true);
		expect(isProblemAction('deploy.unhealthy')).toBe(true);
		expect(isProblemAction('deploy.done')).toBe(false);
	});
	it('makes an initial', () => expect(appInitial(' movie night')).toBe('M'));
});

describe('countdown', () => {
	const at = (ms: number) => new Date(now + ms).toISOString();
	it('counts minutes', () => expect(countdown(at(12 * MIN), now)).toBe('in 12 min'));
	it('counts hours', () => {
		expect(countdown(at(60 * MIN), now)).toBe('in 1 hour');
		expect(countdown(at(3 * 60 * MIN), now)).toBe('in 3 hours');
	});
	it('says any moment now when due or past', () => {
		expect(countdown(at(10_000), now)).toBe('any moment now');
		expect(countdown(at(-5 * MIN), now)).toBe('any moment now');
	});
	it('copes with bad input', () => {
		expect(countdown(null, now)).toBe('');
		expect(countdown('nope', now)).toBe('');
	});
});

describe('promotionHelp', () => {
	it('names the delay for auto', () => expect(promotionHelp('auto', '30m')).toContain('healthy for 30m'));
});

describe('straight to prod', () => {
	it('has a label and a help line with the wait', () => {
		expect(promotionLabel('straight-to-prod')).toBe('Straight to prod');
		expect(promotionHelp('straight-to-prod', '30m', 5)).toContain('after 5 minutes');
		expect(promotionHelp('straight-to-prod', '30m', 0)).toContain('right away');
		expect(promotionHelp('straight-to-prod', '30m', 120)).toContain('after 2 hours');
	});
	it('says the wait in plain words', () => {
		expect(waitText(1)).toBe('1 minute');
		expect(waitText(90)).toBe('90 minutes');
		expect(waitText(60)).toBe('1 hour');
	});
	it('reads the minutes box', () => {
		expect(parseWaitMinutes('0')).toBe(0);
		expect(parseWaitMinutes(' 15 ')).toBe(15);
		expect(parseWaitMinutes('1440')).toBe(1440);
		expect(parseWaitMinutes('1441')).toBeNull();
		expect(parseWaitMinutes('-1')).toBeNull();
		expect(parseWaitMinutes('2.5')).toBeNull();
		expect(parseWaitMinutes('')).toBeNull();
	});
});

describe('bytes', () => {
	it('reads like people write sizes', () => {
		expect(bytes(512)).toBe('512 B');
		expect(bytes(182e6)).toBe('182 MB');
		expect(bytes(5.1e9)).toBe('5.1 GB');
		expect(bytes(-1)).toBe('–');
	});
});

describe('uptime', () => {
	it('says the biggest whole unit', () => {
		expect(uptime(9 * 86400 + 3600)).toBe('9 days');
		expect(uptime(86400)).toBe('1 day');
		expect(uptime(7200)).toBe('2 hours');
		expect(uptime(30)).toBe('1 minute');
		expect(uptime(undefined)).toBe('–');
	});
});

describe('appAddress', () => {
	it('keeps localhost on this computer', () => {
		expect(appAddress('http://localhost:7100', 'localhost')).toBe('http://localhost:7100');
	});
	it('uses the companion host from another device', () => {
		expect(appAddress('http://localhost:7100', '192.168.1.183')).toBe('http://192.168.1.183:7100');
	});
	it('leaves other addresses alone', () => {
		expect(appAddress('https://movies.example.test', '192.168.1.183')).toBe('https://movies.example.test');
	});
});

describe('release versions', () => {
	it('names a release by its version, else its commit', () => {
		expect(releaseName({ version: 'v0.4.0-dev.2', short: '9f3c2ab' })).toBe('v0.4.0-dev.2');
		expect(releaseName({ short: '9f3c2ab' })).toBe('9f3c2ab');
		expect(releaseName({ version: '', short: '9f3c2ab' })).toBe('9f3c2ab');
		expect(releaseName(null)).toBe('');
	});
	it('titles the promote sheet with both versions when it can', () => {
		expect(promoteTitle('v0.4.0-dev.2', 'v0.4.0')).toBe('Promote v0.4.0-dev.2 to prod as v0.4.0');
		expect(promoteTitle(undefined, 'v0.4.0')).toBe('Promote to prod as v0.4.0');
		expect(promoteTitle('v0.4.0-dev.2', '')).toBe('Promote to prod');
		expect(promoteTitle(undefined, undefined)).toBe('Promote to prod');
	});
	it('turns release notes into a plain list', () => {
		const notes = '## Breaking\n\n- drop the old login (#9)\n\n## New\n\n- add x (#5)\n- add y (#6)\n\n## Fixes\n\n- z (#7)\n';
		expect(noteLines(notes)).toEqual(['Breaking: drop the old login (#9)', 'add x (#5)', 'add y (#6)', 'z (#7)']);
		expect(noteLines('')).toEqual([]);
		expect(noteLines(undefined)).toEqual([]);
		expect(noteLines('Just words\n-\n- ')).toEqual([]);
	});
});

describe('changesSummary', () => {
	it('counts each kind', () => expect(changesSummary({ breaking: 1, new: 2, fixes: 3 })).toBe('1 breaking, 2 new, 3 fixes'));
	it('says 1 fix', () => expect(changesSummary({ breaking: 0, new: 2, fixes: 1 })).toBe('2 new, 1 fix'));
	it('is empty without changes', () => {
		expect(changesSummary(undefined)).toBe('');
		expect(changesSummary({ breaking: 0, new: 0, fixes: 0 })).toBe('');
	});
});

describe('noteSections', () => {
	it('splits notes into headings and lines', () => {
		expect(noteSections('## New\n\n- add y (#2)\n- add w\n\n## Fixes\n\n- mend x (#3)')).toEqual([
			{ title: 'New', items: ['add y (#2)', 'add w'] },
			{ title: 'Fixes', items: ['mend x (#3)'] }
		]);
	});
	it('is empty without notes', () => expect(noteSections(undefined)).toEqual([]));
});
