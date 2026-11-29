import { Events } from '@wailsio/runtime';

/**
 * Binder から頼む会話のウィンドウ（app/AgentApp.jsx）と、メインウィンドウ（app/App.jsx）の受け渡し。
 * _docs/ai-editing.md の「Binder から頼む」。
 *
 * バインダーを読み取り専用で開き直す（ロックを外す）・書ける形で開き直すのはメインウィンドウにしかできないので、
 * 会話のウィンドウは Wails のイベントで頼み、メインウィンドウが `<名前>:done` で答える。
 */

// 会話のウィンドウ → メインウィンドウ
export const AgentHandover = "binder:agent:handover"; // 読み取り専用にして（済んでいれば何もしない）、見ているものを返す
export const AgentReload = "binder:agent:reload";     // 返事が来たので、読み取り専用のまま読み直す
export const AgentEnd = "binder:agent:end";           // 会話を終えたので、書ける形で開き直す
// Go（会話のウィンドウが閉じた）→ メインウィンドウ
export const AgentClosed = "binder:agent:closed";

// 答えが来なかったときにあきらめるまで（メインウィンドウは開き直しと保存をするので長めに取る）
const timeoutMs = 60 * 1000;

let seq = 0;

const eventData = (ev) => ev?.data?.[0] ?? ev?.data ?? {};

/**
 * メインウィンドウに頼んで、答え（{ ok, ... }）を待つ。答えが来なければ { ok: false } で解決する。
 */
export function request(name, data = {}) {
  const id = `${Date.now()}-${++seq}`;
  return new Promise((resolve) => {
    let off = () => {};
    const timer = setTimeout(() => { off(); resolve({ ok: false }); }, timeoutMs);
    off = Events.On(name + ":done", (ev) => {
      const d = eventData(ev);
      if (d.id !== id) return;
      clearTimeout(timer);
      off();
      resolve(d);
    });
    Events.Emit(name, { ...data, id });
  });
}

/**
 * メインウィンドウの側: name の頼みを受けて handler の結果を答える。購読をやめる関数を返す。
 * handler は答えの中身（オブジェクト）か、その Promise を返す。
 */
export function answer(name, handler) {
  return Events.On(name, (ev) => {
    const d = eventData(ev);
    Promise.resolve()
      .then(() => handler(d))
      .catch(() => ({ ok: false }))
      .then((res) => Events.Emit(name + ":done", { ...(res || {}), id: d.id }));
  });
}
