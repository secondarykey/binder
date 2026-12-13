import React from 'react'
import {createRoot} from 'react-dom/client'
import { HashRouter } from "react-router";

import './assets/style.css'

import { GetTheme, GetLanguage } from '../bindings/binder/api/app'
import { applyTheme } from './theme'
import { loadLanguage } from './language'

// 共有エンジンにベンダー URL を設定
import Marked from '@shared/editor/engines/Marked'
import Mermaid from '@shared/editor/engines/Mermaid'
import { installEngineInit } from './engineInit'
// 同梱の marked / mermaid とそのバージョンは Lite と共通（@shared/vendor）
import { markedVendorUrl, mermaidVendorUrl, MARKED_VENDOR_VERSION, MERMAID_VENDOR_VERSION } from '@shared/vendor'
Marked.setVendorUrl(markedVendorUrl)
Marked.setVendorVersion(MARKED_VENDOR_VERSION)
Mermaid.setVendorUrl(mermaidVendorUrl)
Mermaid.setVendorVersion(MERMAID_VENDOR_VERSION)

// Binder固有: CDN対応の init を上書き（詳細と、バインダー未オープン時に
// 初期化を見送る理由は engineInit.js のコメントを参照）
installEngineInit()

// 未捕捉の Promise rejection をスナックバーに表示する安全ネット
import { defaultEvent } from './Event'
window.addEventListener('unhandledrejection', (e) => {
  defaultEvent.showErrorMessage(e.reason);
});

const container = document.getElementById('root')
const root = createRoot(container)

// ウィンドウごとの入口は、開くものだけを読み込む（ほかのウィンドウの分の解析・評価を起動に載せない）。
// 静的に import すると全部が 1 つのチャンクに入り、どのウィンドウも全部を解析・評価してから描き始める。
// 上から順に見て、最初に当てはまったものを開く。どれでもなければメインウィンドウ
const params = new URLSearchParams(window.location.search);
const entries = [
  ['agent',          () => import('./app/AgentApp')],
  ['search',         () => import('./app/SearchApp')],
  ['syslog',         () => import('./app/SyslogApp')],
  ['preview',        () => import('./app/PreviewApp')],
  ['overallHistory', () => import('./app/OverallHistoryApp')],
  ['history',        () => import('./app/HistoryApp')],
];
const entry = entries.find(([key]) => params.get(key) === '1');
const loadEntry = entry ? entry[1] : () => import('./app/App');

// テーマ・言語と入口の読み込みを並べて待ってからレンダリング
// （入口を Suspense で待つと、テーマを当てる前の空の画面を挟むので、描く前にそろえる）
Promise.all([
  loadEntry(),
  GetTheme().then(t => applyTheme(t || 'dark')).catch(() => applyTheme('dark')),
  GetLanguage().then(l => loadLanguage(l || 'en')).catch(() => loadLanguage('en')),
]).then(([{ default: Entry }]) => {
  root.render(
      <React.StrictMode>
        <HashRouter>
          <Entry />
        </HashRouter>
      </React.StrictMode>
  )

  // エンジン（marked / mermaid）の先読みはここではしない。この時点ではバインダーが開いておらず、
  // 設定を聞いて見送るだけになる（engineInit.js）。バインダーを開いたあとに App.jsx の loadBinder が温める
});
