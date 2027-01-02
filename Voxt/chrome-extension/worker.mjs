import { makeTasks } from './task.mjs';

const tasks = makeTasks(chrome);
const protocol = 2; // the host must speak the same
let port, requestedSite, failed = false;

// Serialize startup, updates and popup clicks. Restore only the transport,
// never the previous task, tabs or site approvals.
let pending = Promise.resolve();
function enqueue(fn) {
    const next = pending.then(fn);
    pending = next.catch(() => { failed = true; });
    return next;
}

function restore() {
    return enqueue(async () => {
        const { reconnect } = await chrome.storage.local.get('reconnect');
        if (reconnect) await connect();
    });
}
chrome.runtime.onStartup.addListener(restore);
chrome.runtime.onInstalled.addListener(({ reason }) => {
    if (reason === 'update') return restore();
});

async function connect() {
    if (port) return;
    failed = false;
    // This Chrome's name for Voxt. It is not an account of any site.
    let { account } = await chrome.storage.local.get('account');
    if (!account) await chrome.storage.local.set({ account: account = crypto.randomUUID() });
    if (port) return;
    const current = port = chrome.runtime.connectNative('dev.voxt.chrome_bridge');
    current.onDisconnect.addListener(() => {
        const error = chrome.runtime.lastError;
        if (port !== current) return;
        requestedSite = undefined;
        port = undefined;
        failed = !!error;
        void tasks.disconnect();
    });
    current.onMessage.addListener(async (message) => {
        if (port !== current) return;
        if (message.action === 'open') {
            const site = new URL(message.origin);
            const pattern = 'https://' + site.hostname + '/*';
            if (site.protocol !== 'https:' || site.hostname.includes('*') ||
                !await chrome.permissions.contains({ origins: [pattern] })) {
                if (port !== current) return;
                if (site.protocol === 'https:' && !site.hostname.includes('*')) requestedSite = pattern;
                current.postMessage({ id: message.id, ok: false, error: 'site permission' });
                return;
            }
            if (port !== current) return;
            if (requestedSite === pattern) requestedSite = undefined;
        }
        const reply = await tasks.request(message);
        if (port === current) current.postMessage(reply);
    });
    current.postMessage({ ok: true, version: protocol, account });
}

async function popup({ action }) {
    if (action === 'connect') {
        await connect();
        await chrome.storage.local.set({ reconnect: true });
    }
    if (action === 'disconnect') {
        await chrome.storage.local.set({ reconnect: false });
        failed = false;
        const old = port;
        requestedSite = undefined;
        port = undefined;
        old?.disconnect();
        await tasks.disconnect();
    }
    if (action === 'stop') await tasks.stop();
    if (action === 'dismiss') requestedSite = undefined;
    return { ...tasks.state(), requestedSite, connected: !!port, failed, reconnect: !!(await chrome.storage.local.get('reconnect')).reconnect };
}

chrome.runtime.onMessage.addListener((message, sender, reply) => {
    if (sender.id !== chrome.runtime.id) return;
    if (sender.url === chrome.runtime.getURL('popup.html') && !sender.tab) {
        enqueue(() => popup(message)).then(reply, () => reply({ failed: true }));
        return true;
    }
    void tasks.used(message, sender);
});
chrome.tabs.onRemoved.addListener((id) => tasks.removed(id));
chrome.tabs.onUpdated.addListener((id, info) => tasks.changed(id, info));
chrome.windows.onFocusChanged.addListener((id) => tasks.left(id));
chrome.tabs.onActivated.addListener(({ windowId, tabId }) => tasks.left(windowId, tabId));
