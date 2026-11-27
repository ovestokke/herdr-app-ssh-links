import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import test from 'node:test';

const source = await readFile(new URL('../mods/herdr-app-ssh-links/link.js', import.meta.url), 'utf8');
const stubbed = source
    .replace('import { hc, notify } from "herdr";', 'const { hc, notify } = stub;')
    .replace('import { helper } from "./mod-lib.js";', 'const { helper } = stub;')
    .replace('export async function', 'return async function');

const url = 'http://[::1]:3000/a%20b?q=1&x=2#here';
const row = { name: 'dev-box', state: 'connected', target: 'developer@ssh-alias:2222', via: false };

function fixture({ machines = [row], output = '' } = {}) {
    const calls = [];
    const handle = new Function('stub', stubbed)({
        hc: async (args) => {
            calls.push(['hc', args]);
            return { code: 0, stdout: JSON.stringify({ machines }) };
        },
        notify: (note) => calls.push(['notify', note]),
        helper: async (...args) => {
            calls.push(['helper', ...args]);
            if (output instanceof Error) throw output;
            return output;
        },
    });
    return {
        calls,
        click: (machine, destination = url) => handle({ link: { kind: 'url', url: destination }, source: { machine } }),
    };
}

test('local terminal and non-loopback links bypass the mod without a lookup', async () => {
    const { click, calls } = fixture();
    assert.equal(await click(null), 'pass');
    assert.equal(await click('dev-box', 'https://example.net'), 'pass');
    assert.deepEqual(calls, []);
});

test('remote terminal uses the matching Core registration and preserves the full URL', async () => {
    const { click, calls } = fixture({ machines: [{ ...row, name: 'other-box' }, row] });
    assert.equal(await click('dev-box'), 'handled');
    assert.deepEqual(calls, [
        ['hc', ['machine', 'ls', '--json']],
        ['helper', 'open', ['dev-box', 'developer@ssh-alias:2222', url]],
    ]);
});

test('unknown, temporary and custom-transport machines start no tunnel', async () => {
    const { click, calls } = fixture({ machines: [
        { ...row, temporary: true }, { ...row, name: 'via-box', via: true },
    ] });
    for (const name of ['unknown', 'dev-box', 'via-box']) assert.equal(await click(name), 'pass');
    assert.deepEqual(calls.map(([command]) => command), ['hc', 'hc', 'hc']);
});

test('a forwarding error is shown and does not fall through to the local browser', async () => {
    const { click, calls } = fixture({ output: new Error('Port already in use') });
    assert.equal(await click('dev-box'), 'handled');
    assert.equal(calls.at(-1)[1].body, 'Port already in use');
});
