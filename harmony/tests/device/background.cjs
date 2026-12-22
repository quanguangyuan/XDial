// Drive the production binding and task callbacks without an OS scheduler.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const ts = require(process.argv[2]);
const events = {}, stopped = [], views = [], binds = [], unbound = [];
let now = 100000, next = 0;
const kit = {
  deviceInfo: { sdkApiVersion: 26 }, hilog: { info() {} },
  wantAgent: { OperationType: {}, WantAgentFlags: {}, getWantAgent: async opts => opts },
  notificationManager: { SlotType: {}, ContentType: {}, publish: async r => views.push(r) },
  backgroundTaskManager: {
    ContinuousTaskRequest: class {}, BackgroundTaskMode: {}, BackgroundTaskSubmode: {},
    on: (k, fn) => events[k] = fn, off: k => delete events[k],
    startBackgroundRunning: async (ctx, request) => {
      assert.equal(request.wantAgent.wants[0].abilityName, 'EntryAbility');
      return { continuousTaskId: ++next, notificationId: next + 10 };
    },
    stopBackgroundRunning: async (_, id) => stopped.push(id)
  }
};
const ctx = {
  applicationInfo: { name: 'test' },
  connectServiceExtensionAbility: (want, callbacks) => {
    assert.equal(want.parameters.bindOnly, true);
    return binds.push(callbacks);
  },
  disconnectServiceExtensionAbility: async id => unbound.push(id)
};
function load(name) {
  const source = fs.readFileSync('harmony/app/entry/src/main/ets/' + name + '.ets', 'utf8');
  const js = ts.transpileModule(source, {compilerOptions: {
    module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020
  }}).outputText;
  const api = {};
  new Function('exports', 'require', 'Date', js)(api, () => kit, { now: () => now });
  return api[name];
}
const binding = load('ExtensionBinding');
binding.attach(ctx);
binding.sync('A', now - 3001);
assert.equal(binds.length, 0);
binding.sync('A', now);
binding.sync('A', now);
assert.equal(binds.length, 1);
binds[0].onFailed(1);
now += 9999;
binding.sync('A', now);
assert.equal(binds.length, 1);
now++;
binding.sync('A', now);
binds[1].onDisconnect();
binding.sync('A', now);
assert.equal(binds.length, 2);
binding.sync('A', ++now);
binds[1].onDisconnect(); // stale disconnect cannot invalidate a new binding
binding.detach();
assert.deepEqual(unbound, [3]);

const task = load('SessionKeepAlive');
const flush = () => new Promise(resolve => setImmediate(resolve));
const sync = (id = 'A') => task.sync(id, {connected: true, up: 1500, down: 3});
(async () => {
  task.attach(ctx);
  sync(); sync(); await flush();
  assert.equal(next, 1);
  assert.equal(views[0].id, 11);
  assert.match(views[0].content.systemLiveView.text, /1.5 KB.*3 B/);
  now += 29999; sync(); assert.equal(views.length, 1);
  now++; sync(); assert.equal(views.length, 2);
  events.continuousTaskSuspend({continuousTaskId: 1, suspendState: true});
  now += 31000; sync(); assert.equal(views.length, 2);
  events.continuousTaskActive({id: 1}); sync(); assert.equal(views.length, 3);
  events.continuousTaskCancel({id: 99, reason: 1});
  events.continuousTaskCancel({id: 1, reason: 0});
  now += 29999; sync(); await flush(); assert.equal(next, 1);
  now++; sync(); await flush(); assert.equal(next, 2);
  events.continuousTaskCancel({id: 2, reason: 1});
  now += 60000; sync(); await flush(); assert.equal(next, 2);
  sync('B'); await flush(); assert.equal(next, 3);
  sync('C'); await Promise.resolve(); task.detach(); await flush();
  assert.deepEqual(stopped, [3, 4]);
  assert.deepEqual(events, {});
  task.attach(ctx);
  sync('D'); await flush();
  events.continuousTaskCancel({id: 5, reason: 3});
  now += 60000; sync('D'); await flush();
  assert.equal(next, 5, 'removing the notice must not restart the task');
  sync('E'); task.release(); await flush();
  assert.equal(next, 5, 'stop before want agent resolution must not create a task');
  task.detach();
  console.log('Harmony extension binding, live view and continuous task lifecycle passed');
})().catch(err => { console.error(err); process.exitCode = 1; });
