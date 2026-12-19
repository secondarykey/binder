import Scripter from "./Scripter";

const Name = "mermaid";
// mermaid 12 系に渡す設定。
// theme / look / layout は mermaid 12 で既定が変わる（redux-color / neo / elk）ため、
// 11 系の既定を明示して見た目を固定する。initialize の値は図側の指定
// （%%{init}%%・frontmatter・スタイルテンプレート）より優先度が低いため、ユーザの指定は上書きしない。
// トップレベルの layout は 12 の swimlane 既定（swimlane.layout）より優先されるので、
// 図ごとのキーで swimlane だけ専用レイアウトに戻す（11 系では未使用のキーで影響なし）。
// mermaid 12 は flowchart / state のノード最小幅（minNodeWidth: 120）と折り返し幅
// （wrappingWidth: 120）も既定にしたため、11 系の値（最小幅なし・折り返し 200）に戻す
const DefaultOpts = {
  startOnLoad: false,
  theme: 'default',
  look: 'classic',
  layout: 'dagre',
  flowchart: { minNodeWidth: 0, wrappingWidth: 200 },
  state: { minNodeWidth: 0, wrappingWidth: 200 },
  swimlane: { layout: 'swimlane' },
};

// mermaid 13 以降に渡す設定。13 の見た目のまま描くので、見た目の設定は渡さない。
// 前の見た目が欲しい人は、12 の URL を指定するか、図の中（%%{init}%%・frontmatter・
// スタイルテンプレート）で設定する（13 では 12 の default / dark は classic / classic-dark）。
// 上の 12 用の設定を渡すと、look は廃止のため毎回警告になり、ほかは 12 に寄せることになる。
// htmlLabels は 13 では図の中から設定できず、組み込む側しか有効にできないので、ここで有効にする。
// プラグインの入った mermaid-max ならラベルの <span> などを描く。プラグインの無い 13 では描画は変わらず、
// 図ごとに CONFIG_REMOVED_KEY の警告が付くだけ（source: initialize なので mermaidWarnings で外す）
const DefaultOpts13 = {
  startOnLoad: false,
  htmlLabels: true,
};

// 図の先頭の frontmatter（--- で囲んだ部分）。mermaid は先頭にあるものしか frontmatter として読まない
const FrontmatterRe = /^-{3}[ \t]*\r?\n[\s\S]*?\r?\n-{3}[ \t]*\r?\n/;

/**
 * 図の文字列にスタイルテンプレート（%%{init:…}%% の中身の JSON）を付けて返す。
 * - frontmatter があればその後ろに付ける。前に付けると mermaid 12 は frontmatter を読めず構文エラーになる。
 * - 改行を入れずに 1 行で、図の 1 行目の頭に付ける。mermaid は %%{…}%% を取り除いてから読むので、
 *   エラーの行番号が図の行とずれない（改行を入れると 13 は 1 行ずれ、テンプレートが複数行ならその分ずれる）。
 *   JSON の改行は文字列の外にしか無いので、空白にしても中身は変わらない。
 * - テンプレートは frontmatter の config より強く、図に書いた %%{init}%% より弱い（12・13 とも同じ）。
 * Go 側（html_func.go の mermaidWithStyle）も同じ付け方をする。
 */
export function withStyleTemplate(txt, template) {
  if (!template) return txt;
  const directive = `%%{init:${String(template).replace(/\r?\n|\r/g, ' ')}}%%`;
  const m = FrontmatterRe.exec(txt);
  const at = m ? m[0].length : 0;
  return txt.slice(0, at) + directive + txt.slice(at);
}

// getRegisteredDiagramsMetadata() の id のうち、図の書き出しのキーワードではないもの
// （error・---・info は mermaid の中で使う図、flowchart-v2 は flowchart の中の名前）
const NotDiagramKeywords = new Set(['error', '---', 'info', 'flowchart-v2']);

/**
 * 補完に出す図の種類のキーワードを選ぶ。
 * - knownKeywords（Binder が知っているキーワード）のうち、読み込んだ版で書けるもの（detect が id を返すもの）。
 *   graph と flowchart、C4Context などは同じ図でも書き方が違うので、どれも残す。
 * - 13 は -beta を外した名前が正式になった（-beta 付きも別名として書ける）ので、`xxx-beta` は
 *   `xxx` が同じ図になるならそちらを出す。12 は資料が -beta 付きなので、そのまま出す。
 * - getRegisteredDiagramsMetadata() の id は、Binder が知らない図（新しい版で増えた図）を拾うために足す。
 *   ただし knownKeywords ですでに出している図と、図の書き出しではない名前は出さない
 *   （出すと architecture と architecture-beta が並び、error・info なども候補に出る）。
 * @param {string[]} knownKeywords
 * @param {string[]} registered getRegisteredDiagramsMetadata() の id
 * @param {(kw: string) => string|null} detect キーワードの図の id（書けなければ null）
 * @param {boolean} preferBare 13 以降なら true
 * @returns {string[]}
 */
export function selectDiagramTypes(knownKeywords, registered, detect, preferBare) {
  const types = [];
  const covered = new Set();
  const push = (kw, id) => {
    covered.add(id);
    if (!types.includes(kw)) types.push(kw);
  };
  for (const kw of knownKeywords) {
    const id = detect(kw);
    if (!id) continue;
    const bare = kw.endsWith('-beta') ? kw.slice(0, -'-beta'.length) : null;
    push(preferBare && bare && detect(bare) === id ? bare : kw, id);
  }
  for (const kw of registered) {
    if (NotDiagramKeywords.has(kw)) continue;
    const id = detect(kw);
    if (!id || covered.has(id)) continue;
    push(kw, id);
  }
  return types;
}

/**
 * render() の結果の警告（13 から。12 には無い）を、プレビューの警告に出す文字列にして返す。
 * 13 は描けなかった部分（プラグインの要る HTML・数式・アイコン・ELK など）や、図の中で効かない設定を
 * 警告で知らせる（例: HTML_NOT_RENDERED、CONFIG_SECURE_KEY）。
 * source が initialize の警告は Binder が渡した設定から出たもの（プラグインの無い 13 での htmlLabels）で、
 * 利用者には直せないので出さない。
 * @returns {string[]}
 */
export function mermaidWarnings(data) {
  if (!Array.isArray(data?.warnings)) return [];
  return data.warnings
    .filter((w) => w && w.source !== 'initialize')
    .map((w) => (w.code ? `mermaid ${w.code}: ` : 'mermaid: ') + (w.message ?? ''));
}

/** mermaid 本体らしいもの（initialize と render を持つ）なら true */
function isMermaid(m) {
  return !!m && typeof m.initialize === 'function' && typeof m.render === 'function';
}

/**
 * 読み込んだ mermaid が 13 以降なら true。
 * 13 は mermaid.version を持たないので、13 で削除された mermaidAPI が無いことで見分ける
 */
export function isMermaid13(m) {
  return !!m && typeof m.initialize === 'function' && m.mermaidAPI === undefined;
}

/** 読み込んだ mermaid の版に合う initialize の設定を返す */
export function defaultOptsFor(m) {
  return isMermaid13(m) ? DefaultOpts13 : DefaultOpts;
}

/**
 * render() の結果の SVG を、ラベルまで入った XML の文字列にして返す。
 * プレビュー・公開・ダウンロードはどれもこの文字列を使い、公開では .svg のファイルになって
 * ノートから <img> で読まれる。<img> の SVG は XML として読まれるので、XML として正しくないと画像ごと出ない。
 * - mermaid の SVG は HTML の書き方の文字列で、ラベルに <br>・&nbsp;・<img> を書いた図や click のリンクの図は
 *   XML として読めない（12.1.0・12.4.1 で確認）。画面の外の要素に HTML として入れ、XMLSerializer で書き出し直す。
 * - 13 の HTML ラベルは render() の文字列に入っておらず、DOM に入れて bindFunctions を呼んだときに入るので、
 *   書き出す前に呼ぶ。12 の bindFunctions はクリックの処理を付けるだけなので呼ばない
 */
export function completeSvg(m, data) {
  if (typeof data?.svg !== 'string' || typeof document === 'undefined') {
    return data;
  }
  const host = document.createElement('div');
  host.style.cssText = 'position:absolute;left:-100000px;top:0;visibility:hidden;';
  document.body.appendChild(host);
  try {
    host.innerHTML = data.svg;
    const svg = host.querySelector('svg');
    if (!svg) return data;
    if (isMermaid13(m) && typeof data.bindFunctions === 'function') {
      data.bindFunctions(host);
    }
    return { ...data, svg: new XMLSerializer().serializeToString(svg) };
  } finally {
    host.remove();
  }
}

// ダイアグラムスタイルテンプレートのキャッシュ（テンプレートID → 内容文字列）
const _styleCache = {};

// レンダリング済み SVG のキャッシュ（テキスト全文 → mermaid.render の結果）。
// プレビュー更新のたびに変更のない図まで再レンダリングされるのを防ぐ。
// スタイルテンプレートの内容は fullTxt（キー）に含まれるため個別の無効化は不要。
// initialize（テーマ等）が変わると同じテキストでも結果が変わるため世代番号で無効化する
const _svgCache = new Map();
const SVG_CACHE_LIMIT = 50;
let _generation = 0;

// render に渡すID用の連番。生成されたSVGはこのIDをスタイル指定に埋め込むため、
// 1つの文書に複数の図がある場合に重複させてはいけない
let _renderSeq = 0;

function invalidateSvgCache() {
  _generation++;
  _svgCache.clear();
}

/**
 * mermaid を利用してパースするクラス
 *
 * ベンダー URL は setVendorUrl() で設定する。
 * CDN対応等の拡張は各アプリ側のラッパーで行う。
 */
class MermaidScript {

  static _vendorUrl = null;
  static _vendorVersion = null;
  // init() の多重実行を防ぐための in-flight Promise（Marked と同じ）。
  // 先読み・エディタの候補（getDiagramTypes）・初回 parse() が重なっても、5MB ある本体を 1 回だけ読む
  static _initPromise = null;
  // reset() のたびに進める。読み込み中に reset() されたら、その読み込みの結果は使わない
  static _epoch = 0;
  // 今の mermaid を読むときに指定した URL（ベンダー版なら null）。init() / loadAndValidate() が記録する
  static _requestedUrl = null;

  /**
   * ベンダー JS の URL を設定する（アプリ起動時に一度呼ぶ）
   */
  static setVendorUrl(url) {
    MermaidScript._vendorUrl = url;
  }

  /**
   * バンドルした mermaid のバージョンを設定する（各アプリの main.jsx で一度呼ぶ）
   */
  static setVendorVersion(version) {
    MermaidScript._vendorVersion = version;
  }

  /**
   * バンドルした mermaid のバージョン（未指定時に動作する版）を返す。
   */
  static getVendorVersion() {
    return MermaidScript._vendorVersion;
  }

  static isExists() {
    return Scripter.isExists(Name)
  }

  static reset() {
    delete globalThis.mermaid;
    MermaidScript._initPromise = null;
    MermaidScript._epoch++;
    MermaidScript._requestedUrl = null;
    invalidateSvgCache();
  }

  /** reset() のたびに進む番号。各アプリの init が、読み込み中に reset() されたかを確かめるのに使う */
  static getEpoch() {
    return MermaidScript._epoch;
  }

  /** 読み込み中（init() が終わっていない）なら true */
  static isLoading() {
    return MermaidScript._initPromise !== null;
  }

  /** 今の mermaid を読むときに指定した URL（ベンダー版なら null） */
  static getRequestedUrl() {
    return MermaidScript._requestedUrl;
  }

  /**
   * 未ロードなら init() を一度だけ実行する（多重実行は in-flight Promise で共有）。
   * 先読み・候補の取得・parse() のどこから呼んでも、本体を二重に読まない。
   * @param {string} [url] CDN URL（省略時は各アプリの init が決める）
   * @param {object} [opts] mermaid.initialize に渡すオプション
   * @returns {Promise<void>}
   */
  static ensureInit(url, opts) {
    if (globalThis.mermaid !== undefined) return Promise.resolve();
    if (!this._initPromise) {
      const p = Promise.resolve(this.init(url, opts)).finally(() => {
        if (MermaidScript._initPromise === p) MermaidScript._initPromise = null;
      });
      MermaidScript._initPromise = p;
    }
    return MermaidScript._initPromise;
  }

  /**
   * ベンダー版で初期化する。
   * @param {string} [url] CDN URL（省略時はベンダー版）
   * @param {object} [opts] mermaid.initialize に渡すオプション（省略時は読み込んだ版に合わせた既定）
   */
  static async init(url, opts) {
    if (globalThis.mermaid !== undefined) {
      return;
    }
    const epoch = MermaidScript._epoch;

    var mermaid = null;
    if (url) {
      mermaid = await MermaidScript.tryLoadUrl(url);
      if (!mermaid) {
        console.warn("CDN URL failed, falling back to vendor");
      }
    }
    if (!mermaid) {
      mermaid = await Scripter.loadScript(MermaidScript._vendorUrl, Name);
    }

    // 読んでいる間に reset() された（バインダーを切り替えた）。前のバインダーの設定で読んだものなので使わない。
    // ベンダー版（UMD）は読み込んだ時点で globalThis.mermaid に入るので、自分が入れたものなら外す
    if (epoch !== MermaidScript._epoch) {
      if (globalThis.mermaid === mermaid) delete globalThis.mermaid;
      return;
    }

    mermaid.initialize(opts || defaultOptsFor(mermaid));
    globalThis.mermaid = mermaid;
    MermaidScript._requestedUrl = url || null;
    invalidateSvgCache();
  }

  /**
   * URLからmermaidを読み込む（ESM → UMD の順に試行）
   * @param {string} url
   * @returns {object|null} mermaidインスタンス。失敗時null
   */
  static async tryLoadUrl(url) {
    try {
      const m = await Scripter.import(url);
      if (isMermaid(m?.default)) return m.default;
      // UMD（mermaid.min.js）も import() 自体は通るが、default が無い。
      // 実行されたときに globalThis.mermaid に入っていればそれを使う。
      // 同じ URL の import() は 2 回目から実行されないので、入っていなければ <script> で読み直す
      if (isMermaid(globalThis.mermaid)) return globalThis.mermaid;
    } catch (esmErr) {
      // ESM として読めない。下で <script> として読む
    }
    try {
      const m = await Scripter.loadScript(url, Name);
      return isMermaid(m) ? m : null;
    } catch (umdErr) {
      return null;
    }
  }

  /**
   * 指定URLでmermaidを読み込み、失敗時はベンダー版にフォールバック。
   * @param {string} url
   * @returns {{ success: boolean }}
   */
  static async loadAndValidate(url) {
    // 読み込み中の init() があれば、その結果は使わない
    MermaidScript.reset();

    var mermaid = null;
    if (url) {
      mermaid = await MermaidScript.tryLoadUrl(url);
    }
    var success = (mermaid !== null);
    if (!mermaid) {
      mermaid = await Scripter.loadScript(MermaidScript._vendorUrl, Name);
    }
    mermaid.initialize(defaultOptsFor(mermaid));
    globalThis.mermaid = mermaid;
    MermaidScript._requestedUrl = url || null;
    invalidateSvgCache();
    return { success };
  }

  /**
   * スタイルテンプレートをキャッシュに設定する
   */
  static setStyleTemplate(id, content) {
    if (id) _styleCache[id] = content;
  }

  /**
   * スタイルテンプレートがキャッシュ済みかを返す
   */
  static hasStyleTemplate(id) {
    return !!(id && _styleCache[id]);
  }

  /**
   * キャッシュしたスタイルテンプレートを図の文字列に付けて返す（無ければそのまま）
   */
  static applyStyleTemplate(txt, id) {
    if (!id || !_styleCache[id]) return txt;
    return withStyleTemplate(txt, _styleCache[id]);
  }

  /**
   * テキストが Mermaid 構文かどうかを判定する。
   * @param {string} txt
   * @returns {Promise<boolean>} Mermaid 構文なら true
   */
  static async detectType(txt) {
    if (!txt || !txt.trim()) return false;
    try {
      if (!this.isExists()) {
        await this.ensureInit();
      }
      globalThis.mermaid.detectType(txt);
      return true;
    } catch {
      return false;
    }
  }

  /**
   * 読み込んだ mermaid で書ける図の種類のキーワード（補完候補）を返す。
   * knownKeywords と getRegisteredDiagramsMetadata() の id を detectType() に通して選ぶ（selectDiagramTypes）。
   * @param {string[]} knownKeywords - 既知のキーワード候補
   * @returns {Promise<string[]>} ダイアグラムキーワードの配列
   */
  static async getDiagramTypes(knownKeywords = []) {
    if (!this.isExists()) {
      await this.ensureInit();
    }
    const m = globalThis.mermaid;
    if (!m?.detectType) return [];
    const registered = m.getRegisteredDiagramsMetadata
      ? m.getRegisteredDiagramsMetadata().map((o) => o.id)
      : [];
    const detect = (kw) => {
      try {
        return m.detectType(kw);
      } catch {
        return null; // detectType が例外を投げる = 無効なキーワード
      }
    };
    return selectDiagramTypes(knownKeywords, registered, detect, isMermaid13(m));
  }

  /**
   * mermaidでパースしてSVGを生成する
   * @param {string} txt
   * @param {string} [styleTemplateId]
   */
  static async parse(txt, styleTemplateId) {
    const fullTxt = this.applyStyleTemplate(txt, styleTemplateId);

    const cacheKey = _generation + ':' + fullTxt;
    const cached = _svgCache.get(cacheKey);
    if (cached) {
      // ヒットしたエントリを最新に繰り上げる（挿入順 Map による簡易 LRU）
      _svgCache.delete(cacheKey);
      _svgCache.set(cacheKey, cached);
      return cached;
    }

    return new Promise((res, rej) => {
      const renderId = 'mermaid-render-' + Date.now() + '-' + (++_renderSeq);
      var func = function () {
        mermaid.parse(fullTxt).then(() => {
          mermaid.render(renderId, fullTxt).then((rendered) => {
            const data = completeSvg(mermaid, rendered);
            _svgCache.set(cacheKey, data);
            if (_svgCache.size > SVG_CACHE_LIMIT) {
              _svgCache.delete(_svgCache.keys().next().value);
            }
            res(data);
          }).catch((err) => {
            rej(err);
          });
        }).catch((err) => {
          rej(err);
        });
      }

      if (this.isExists()) {
        func();
        return;
      }

      this.ensureInit().then(() => {
        func();
      }).catch((err) => {
        rej(err);
      })
    })
  }
}

export default MermaidScript;
