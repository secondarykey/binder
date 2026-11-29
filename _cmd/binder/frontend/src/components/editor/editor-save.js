import { SaveNote, SaveDiagram, SaveTemplate } from "../../../bindings/binder/api/app";
import { Mode } from "../../mode";

//指定秒数での実行処理
// 返す関数の flush() で、待っている呼び出しをすぐに実行する（待っているものが無ければ何もしない）
const debouncePromiss = (fn, delay) => {
  var timer = null;
  // 待っている呼び出し（{ args, resolve }）
  var pending = null;

  const run = () => {
    const p = pending;
    pending = null;
    timer = null;
    if (!p) return Promise.resolve();
    const r = fn.apply(null, p.args);
    p.resolve(r);
    return Promise.resolve(r);
  };

  const debounced = function (...args) {
    clearTimeout(timer);
    return new Promise((resolve) => {
      pending = { args, resolve };
      timer = setTimeout(run, delay);
    });
  };
  debounced.flush = () => {
    clearTimeout(timer);
    return run();
  };
  return debounced;
}

//テキストの保存処理（デバウンス）
const writeFn = debouncePromiss((mode, id, txt) => {
  if (mode === Mode.note) {
    return SaveNote(id, txt);
  } else if (mode === Mode.diagram) {
    return SaveDiagram(id, txt);
  } else if (mode === Mode.template) {
    return SaveTemplate(id, txt);
  }
}, 1000);

// flushSave は、入力のあと保存を待っている本文をすぐに保存する（Binder から頼む前に、未記録の変更を記録するため）
const flushSave = () => writeFn.flush();

export { writeFn, flushSave };
