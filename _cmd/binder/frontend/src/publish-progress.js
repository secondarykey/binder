import { Events } from '@wailsio/runtime';
import Event from './Event';

/**
 * 公開（GenerateAll）の進み具合。
 *
 * 公開は 3 つの段に分かれる。
 *   render — 画面でアイテムを描く（marked・mermaid）。画面が数える
 *   write  — Go がテンプレートを通して HTML を作り docs へ書き出す。Go が 1 件ごとに知らせる（binder:publish:progress）
 *   record — Go がまとめて記録する。数えられない
 * render と write を半分ずつにし、record は進みの読めない表示にする
 * （以前は render だけを数えていたので、書き出しと記録の間、99% 辺りで止まって見えた）。
 */
export const PublishProgressEvent = "binder:publish:progress";

export const Phase = { Render: "render", Write: "write", Record: "record" };

/**
 * 進み具合の表示。value が null なら進みの読めない表示にする。
 * @param {{ phase?: string, current: number, total: number }} p
 * @returns {{ value: number|null, label: string, params: object }}
 */
export function progressView(p) {
  const total = p?.total ?? 0;
  const current = Math.min(p?.current ?? 0, total);
  const ratio = total > 0 ? current / total : 0;
  const params = { current, total };
  switch (p?.phase) {
    case Phase.Write:
      return { value: 50 + ratio * 50, label: "publishModal.progressWrite", params };
    case Phase.Record:
      return { value: null, label: "publishModal.progressRecord", params };
    default:
      return { value: ratio * 50, label: "publishModal.progressRender", params };
  }
}

/**
 * fn（GenerateAll を呼ぶ処理）の間だけ Go からの進み具合を受け取り、Event.PublishProgress として流す。
 */
export async function withPublishProgress(evt, fn) {
  const off = Events.On(PublishProgressEvent, (event) => {
    const data = event?.data?.[0] ?? event?.data;
    if (!data) return;
    evt.raise(Event.PublishProgress, { running: true, phase: data.phase, current: data.current, total: data.total });
  });
  try {
    return await fn();
  } finally {
    if (typeof off === "function") off();
  }
}
